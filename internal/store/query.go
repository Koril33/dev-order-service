package store

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/Koril33/dev-order-service/internal/db"
)

// OrderRow 订单列表行（含明细）
type OrderRow struct {
	OrderNo    string
	Status     string
	TotalPrice int
	CreatedAt  string
	Items      []db.OrderItem
}

// OrderDetail 订单详情（含明细）
type OrderDetail struct {
	OrderNo      string
	Status       string
	TotalPrice   int
	Items        []db.OrderItem
	CreatedAt    string
	PaidAt       *string
	ShippedAt    *string
	CancelledAt  *string
	CompletedAt  *string
	CancelReason string
}

// AdminOrderRow 后台全站订单行
type AdminOrderRow struct {
	OrderNo    string
	Username   string
	TotalPrice int
	Status     string
	CreatedAt  string
	Items      []db.OrderItem
}

// DayCount 按日统计
type DayCount struct {
	Day   string `json:"day"`
	Count int    `json:"count"`
}

// AdminStats 运营概览
type AdminStats struct {
	TodayOrders  int
	TodayPaid    int
	Pending      int
	Last7Days    []DayCount
	StatusCounts map[string]int
}

// 商品列表查询列
const productCols = `id, name, category, description, price, stock, is_seckill,
	COALESCE(seckill_price,0), seckill_start_at, seckill_end_at, status, image_url, created_at, updated_at`

func scanProduct(scan func(...any) error) (db.Product, error) {
	var p db.Product
	err := scan(&p.ID, &p.Name, &p.Category, &p.Description, &p.Price, &p.Stock, &p.IsSeckill,
		&p.SeckillPrice, &p.SeckillStartAt, &p.SeckillEndAt, &p.Status, &p.ImageURL, &p.CreatedAt, &p.UpdatedAt)
	return p, err
}

// ListProducts 商品分页搜索排序（仅上架商品），返回列表、总数、分类列表
func (s *PostgresStore) ListProducts(ctx context.Context, q, category, sort string, page, size int) ([]db.Product, int, []string, error) {
	orderBy := "id ASC"
	switch sort {
	case "price_asc":
		orderBy = "price ASC"
	case "price_desc":
		orderBy = "price DESC"
	case "stock_desc":
		orderBy = "stock DESC"
	case "newest":
		orderBy = "created_at DESC"
	}
	where := "status='live' AND ($1 = '' OR name ILIKE '%' || $1 || '%') AND ($2 = '' OR category = $2)"

	var total int
	if err := s.pool.QueryRow(ctx, "SELECT count(*) FROM products WHERE "+where, q, category).Scan(&total); err != nil {
		return nil, 0, nil, err
	}
	rows, err := s.pool.Query(ctx,
		"SELECT "+productCols+" FROM products WHERE "+where+" ORDER BY "+orderBy+" LIMIT $3 OFFSET $4",
		q, category, size, (page-1)*size)
	if err != nil {
		return nil, 0, nil, err
	}
	defer rows.Close()

	var products []db.Product
	for rows.Next() {
		p, err := scanProduct(rows.Scan)
		if err == nil {
			products = append(products, p)
		}
	}

	var csv string
	_ = s.pool.QueryRow(ctx, "SELECT string_agg(DISTINCT category, ',' ORDER BY category) FROM products WHERE status='live'").Scan(&csv)
	return products, total, splitCSV(csv), nil
}

func splitCSV(s string) []string {
	if s == "" {
		return []string{}
	}
	var out []string
	cur := ""
	for _, r := range s {
		if r == ',' {
			if cur != "" {
				out = append(out, cur)
			}
			cur = ""
		} else {
			cur += string(r)
		}
	}
	if cur != "" {
		out = append(out, cur)
	}
	return out
}

// 订单明细聚合列（json_agg → []db.OrderItem）
const itemsAgg = `COALESCE(json_agg(json_build_object(
	'product_id', oi.product_id,
	'product_name', oi.product_name,
	'product_price', oi.product_price,
	'quantity', oi.quantity,
	'line_total', oi.line_total
) ORDER BY oi.id) FILTER (WHERE oi.id IS NOT NULL), '[]'::json)`

func unmarshalItems(b []byte) []db.OrderItem {
	var items []db.OrderItem
	_ = json.Unmarshal(b, &items)
	return items
}

// ListOrders 订单分页搜索筛选（按明细聚合）
func (s *PostgresStore) ListOrders(ctx context.Context, userID int64, q, status string, page, size int) ([]OrderRow, int, error) {
	where := `o.user_id = $1 AND ($2 = '' OR o.status = $2)
		AND ($3 = '' OR EXISTS (SELECT 1 FROM order_items oi2 WHERE oi2.order_id=o.id AND oi2.product_name ILIKE '%' || $3 || '%'))`
	var total int
	if err := s.pool.QueryRow(ctx, "SELECT count(*) FROM orders o WHERE "+where, userID, status, q).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := s.pool.Query(ctx,
		"SELECT o.order_no, o.status, o.total_price, to_char(o.created_at,'YYYY-MM-DD HH24:MI:SS'), "+itemsAgg+" "+
			"FROM orders o LEFT JOIN order_items oi ON oi.order_id=o.id WHERE "+where+
			" GROUP BY o.id ORDER BY o.created_at DESC LIMIT $4 OFFSET $5",
		userID, status, q, size, (page-1)*size)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var out []OrderRow
	for rows.Next() {
		var r OrderRow
		var itemsJSON []byte
		if err := rows.Scan(&r.OrderNo, &r.Status, &r.TotalPrice, &r.CreatedAt, &itemsJSON); err == nil {
			r.Items = unmarshalItems(itemsJSON)
			out = append(out, r)
		}
	}
	return out, total, nil
}

// GetOrder 订单详情
func (s *PostgresStore) GetOrder(ctx context.Context, userID int64, orderNo string) (OrderDetail, error) {
	var o OrderDetail
	err := s.pool.QueryRow(ctx,
		`SELECT o.order_no, o.status, o.total_price,
			to_char(o.created_at,'YYYY-MM-DD HH24:MI:SS'),
			to_char(o.paid_at,'YYYY-MM-DD HH24:MI:SS'),
			to_char(o.shipped_at,'YYYY-MM-DD HH24:01:SS'),
			to_char(o.cancelled_at,'YYYY-MM-DD HH24:MI:SS'),
			to_char(o.completed_at,'YYYY-MM-DD HH24:MI:SS'),
			COALESCE(o.cancel_reason,'')
		 FROM orders o WHERE o.order_no=$1 AND o.user_id=$2`, orderNo, userID).
		Scan(&o.OrderNo, &o.Status, &o.TotalPrice, &o.CreatedAt, &o.PaidAt, &o.ShippedAt, &o.CancelledAt, &o.CompletedAt, &o.CancelReason)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return o, ErrOrderNotFound
		}
		return o, err
	}
	rows, err := s.pool.Query(ctx,
		"SELECT product_id, product_name, product_price, quantity, line_total FROM order_items WHERE order_id=(SELECT id FROM orders WHERE order_no=$1) ORDER BY id", orderNo)
	if err != nil {
		return o, err
	}
	defer rows.Close()
	for rows.Next() {
		var it db.OrderItem
		if err := rows.Scan(&it.ProductID, &it.ProductName, &it.ProductPrice, &it.Quantity, &it.LineTotal); err == nil {
			o.Items = append(o.Items, it)
		}
	}
	return o, nil
}

// GetUserBalance 用户余额 + 订单数
func (s *PostgresStore) GetUserBalance(ctx context.Context, userID int64) (int, int, error) {
	var balance, orderCount int
	if err := s.pool.QueryRow(ctx, "SELECT balance FROM users WHERE id=$1", userID).Scan(&balance); err != nil {
		return 0, 0, err
	}
	_ = s.pool.QueryRow(ctx, "SELECT count(*) FROM orders WHERE user_id=$1", userID).Scan(&orderCount)
	return balance, orderCount, nil
}

// Recharge 充值
func (s *PostgresStore) Recharge(ctx context.Context, userID int64, amount int) error {
	_, err := s.pool.Exec(ctx, "UPDATE users SET balance=balance+$1 WHERE id=$2", amount, userID)
	return err
}

// AdminListProducts 后台商品列表（分页 + 筛选）
func (s *PostgresStore) AdminListProducts(ctx context.Context, page, size int, q, category, status string) ([]db.Product, int, error) {
	where := "($3 = '' OR name ILIKE '%' || $3 || '%') AND ($4 = '' OR category = $4) AND ($5 = '' OR status = $5)"
	var total int
	if err := s.pool.QueryRow(ctx, "SELECT count(*) FROM products WHERE "+where, q, category, status).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := s.pool.Query(ctx,
		"SELECT "+productCols+" FROM products WHERE "+where+" ORDER BY id DESC LIMIT $1 OFFSET $2",
		size, (page-1)*size, q, category, status)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var out []db.Product
	for rows.Next() {
		p, err := scanProduct(rows.Scan)
		if err == nil {
			out = append(out, p)
		}
	}
	return out, total, nil
}

// AdminCreateProduct 创建商品，返回新商品 ID
func (s *PostgresStore) AdminCreateProduct(ctx context.Context, p AdminProductParams) (int64, error) {
	var id int64
	err := s.pool.QueryRow(ctx,
		`INSERT INTO products(name, category, description, price, stock, is_seckill, seckill_price, seckill_start_at, seckill_end_at, status, image_url)
		 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11) RETURNING id`,
		p.Name, p.Category, p.Description, p.Price, p.Stock, p.IsSeckill, p.SeckillPrice, p.SeckillStartAt, p.SeckillEndAt, p.Status, p.ImageURL).Scan(&id)
	return id, err
}

// AdminUpdateProduct 更新商品（含库存）
func (s *PostgresStore) AdminUpdateProduct(ctx context.Context, p AdminProductParams) error {
	ct, err := s.pool.Exec(ctx,
		`UPDATE products SET name=$2, category=$3, description=$4, price=$5, stock=$6, is_seckill=$7,
			seckill_price=$8, seckill_start_at=$9, seckill_end_at=$10, status=$11, image_url=$12, updated_at=now()
		 WHERE id=$1`,
		p.ID, p.Name, p.Category, p.Description, p.Price, p.Stock, p.IsSeckill, p.SeckillPrice, p.SeckillStartAt, p.SeckillEndAt, p.Status, p.ImageURL)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return ErrOrderNotFound
	}
	return nil
}

// AdminAdjustStock 独立调整库存（设置绝对值）
func (s *PostgresStore) AdminAdjustStock(ctx context.Context, productID int64, newStock int) error {
	ct, err := s.pool.Exec(ctx,
		"UPDATE products SET stock=$2, updated_at=now() WHERE id=$1", productID, newStock)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return ErrOrderNotFound
	}
	return nil
}

// AdminListOrders 后台全站订单（分页 + 订单号/买家/商品/状态/起始日期筛选）
func (s *PostgresStore) AdminListOrders(ctx context.Context, q, status, from string, page, size int) ([]AdminOrderRow, int, error) {
	where := `($1 = '' OR o.order_no ILIKE '%' || $1 || '%' OR u.username ILIKE '%' || $1 || '%'
		OR EXISTS (SELECT 1 FROM order_items oi2 WHERE oi2.order_id=o.id AND oi2.product_name ILIKE '%' || $1 || '%'))
		AND ($2 = '' OR o.status = $2)
		AND ($3 = '' OR o.created_at >= $3::date)`
	var total int
	if err := s.pool.QueryRow(ctx,
		"SELECT count(*) FROM orders o JOIN users u ON u.id=o.user_id WHERE "+where, q, status, from).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := s.pool.Query(ctx,
		"SELECT o.order_no, u.username, o.total_price, o.status, to_char(o.created_at,'YYYY-MM-DD HH24:MI:SS'), "+itemsAgg+" "+
			"FROM orders o JOIN users u ON u.id=o.user_id LEFT JOIN order_items oi ON oi.order_id=o.id WHERE "+where+
			" GROUP BY o.id, u.username ORDER BY o.created_at DESC LIMIT $4 OFFSET $5",
		q, status, from, size, (page-1)*size)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var out []AdminOrderRow
	for rows.Next() {
		var r AdminOrderRow
		var itemsJSON []byte
		if err := rows.Scan(&r.OrderNo, &r.Username, &r.TotalPrice, &r.Status, &r.CreatedAt, &itemsJSON); err == nil {
			r.Items = unmarshalItems(itemsJSON)
			out = append(out, r)
		}
	}
	return out, total, nil
}

// AdminExportOrders 同条件导出（无分页，返回全部）
func (s *PostgresStore) AdminExportOrders(ctx context.Context, q, status, from string) ([]AdminOrderRow, error) {
	rows, err := s.pool.Query(ctx,
		"SELECT o.order_no, u.username, o.total_price, o.status, to_char(o.created_at,'YYYY-MM-DD HH24:MI:SS'), "+itemsAgg+" "+
			"FROM orders o JOIN users u ON u.id=o.user_id LEFT JOIN order_items oi ON oi.order_id=o.id WHERE "+
			`($1 = '' OR o.order_no ILIKE '%' || $1 || '%' OR u.username ILIKE '%' || $1 || '%'
			OR EXISTS (SELECT 1 FROM order_items oi2 WHERE oi2.order_id=o.id AND oi2.product_name ILIKE '%' || $1 || '%'))
			AND ($2 = '' OR o.status = $2)
			AND ($3 = '' OR o.created_at >= $3::date)`+
			" GROUP BY o.id, u.username ORDER BY o.created_at DESC",
		q, status, from)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []AdminOrderRow
	for rows.Next() {
		var r AdminOrderRow
		var itemsJSON []byte
		if err := rows.Scan(&r.OrderNo, &r.Username, &r.TotalPrice, &r.Status, &r.CreatedAt, &itemsJSON); err == nil {
			r.Items = unmarshalItems(itemsJSON)
			out = append(out, r)
		}
	}
	return out, nil
}

// AdminOverview 运营概览统计
func (s *PostgresStore) AdminOverview(ctx context.Context) (AdminStats, error) {
	var st AdminStats
	st.StatusCounts = map[string]int{}

	_ = s.pool.QueryRow(ctx, "SELECT count(*) FROM orders WHERE created_at >= CURRENT_DATE").Scan(&st.TodayOrders)
	_ = s.pool.QueryRow(ctx,
		"SELECT COALESCE(sum(total_price),0) FROM orders WHERE status IN ('PAID','SHIPPED','COMPLETED') AND paid_at >= CURRENT_DATE").Scan(&st.TodayPaid)
	_ = s.pool.QueryRow(ctx, "SELECT count(*) FROM orders WHERE status='CREATED'").Scan(&st.Pending)

	rows, err := s.pool.Query(ctx,
		"SELECT to_char(d.day,'YYYY-MM-DD'), COALESCE(count(o.id),0) "+
			"FROM (SELECT CURRENT_DATE - i AS day FROM generate_series(0,6) AS i) d "+
			"LEFT JOIN orders o ON o.created_at::date = d.day "+
			"GROUP BY d.day ORDER BY d.day")
	if err != nil {
		return st, err
	}
	defer rows.Close()
	for rows.Next() {
		var d DayCount
		if err := rows.Scan(&d.Day, &d.Count); err == nil {
			st.Last7Days = append(st.Last7Days, d)
		}
	}

	rows2, err := s.pool.Query(ctx, "SELECT status, count(*) FROM orders GROUP BY status")
	if err != nil {
		return st, err
	}
	defer rows2.Close()
	for rows2.Next() {
		var k string
		var v int
		if err := rows2.Scan(&k, &v); err == nil {
			st.StatusCounts[k] = v
		}
	}
	return st, nil
}

// FindUserByUsername 按用户名查用户（登录用），返回 id + password_hash
func (s *PostgresStore) FindUserByUsername(ctx context.Context, username string) (int64, string, error) {
	var id int64
	var hash string
	err := s.pool.QueryRow(ctx, "SELECT id, password_hash FROM users WHERE username=$1", username).Scan(&id, &hash)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, "", ErrOrderNotFound
		}
		return 0, "", err
	}
	return id, hash, nil
}

// CreateUser 注册用户，返回新用户 ID
func (s *PostgresStore) CreateUser(ctx context.Context, username, passwordHash string, balance int) (int64, error) {
	var id int64
	err := s.pool.QueryRow(ctx,
		"INSERT INTO users(username, password_hash, balance) VALUES($1,$2,$3) RETURNING id",
		username, passwordHash, balance).Scan(&id)
	return id, err
}

// OrderStatusRemain 返回订单状态和支付剩余秒数（仅 CREATED 时有效，否则 0）
func (s *PostgresStore) OrderStatusRemain(ctx context.Context, userID int64, orderNo string) (string, int, error) {
	var status string
	var remain int
	err := s.pool.QueryRow(ctx,
		`SELECT o.status,
		        CASE WHEN o.status='CREATED' THEN
		            GREATEST(EXTRACT(EPOCH FROM (o.expires_at - now()))::int, 0)
		        ELSE 0 END
		 FROM orders o WHERE o.order_no=$1 AND o.user_id=$2`,
		orderNo, userID).Scan(&status, &remain)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", 0, ErrOrderNotFound
		}
		return "", 0, err
	}
	if remain < 0 {
		remain = 0
	}
	return status, remain, nil
}
