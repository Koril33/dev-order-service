package store

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/Koril33/dev-order-service/internal/db"
)

// OrderRow 订单列表行
type OrderRow struct {
	OrderNo     string
	ProductName string
	Quantity    int
	TotalPrice  int
	Status      string
	CreatedAt   string
}

// OrderDetail 订单详情
type OrderDetail struct {
	OrderNo     string
	ProductName string
	Quantity    int
	TotalPrice  int
	Status      string
	CreatedAt   string
	PaidAt      *string
	ShippedAt   *string
	CancelledAt *string
}

// ListProducts 商品分页搜索排序，返回列表、总数、分类列表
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
	where := "($1 = '' OR name ILIKE '%' || $1 || '%') AND ($2 = '' OR category = $2)"

	var total int
	if err := s.pool.QueryRow(ctx, "SELECT count(*) FROM products WHERE "+where, q, category).Scan(&total); err != nil {
		return nil, 0, nil, err
	}
	rows, err := s.pool.Query(ctx,
		"SELECT id, name, category, price, stock, is_seckill FROM products WHERE "+where+" ORDER BY "+orderBy+" LIMIT $3 OFFSET $4",
		q, category, size, (page-1)*size)
	if err != nil {
		return nil, 0, nil, err
	}
	defer rows.Close()

	var products []db.Product
	for rows.Next() {
		var p db.Product
		if err := rows.Scan(&p.ID, &p.Name, &p.Category, &p.Price, &p.Stock, &p.IsSeckill); err == nil {
			products = append(products, p)
		}
	}

	var csv string
	_ = s.pool.QueryRow(ctx, "SELECT string_agg(DISTINCT category, ',' ORDER BY category) FROM products").Scan(&csv)
	categories := splitCSV(csv)
	return products, total, categories, nil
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

// ListOrders 订单分页搜索筛选
func (s *PostgresStore) ListOrders(ctx context.Context, userID int64, q, status string, page, size int) ([]OrderRow, int, error) {
	where := "o.user_id = $1 AND ($2 = '' OR p.name ILIKE '%' || $2 || '%') AND ($3 = '' OR o.status = $3)"
	var total int
	if err := s.pool.QueryRow(ctx,
		"SELECT count(*) FROM orders o JOIN products p ON o.product_id=p.id WHERE "+where, userID, q, status).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := s.pool.Query(ctx,
		"SELECT o.order_no, p.name, o.quantity, o.total_price, o.status, to_char(o.created_at,'YYYY-MM-DD HH24:MI:SS') "+
			"FROM orders o JOIN products p ON o.product_id=p.id WHERE "+where+
			" ORDER BY o.created_at DESC LIMIT $4 OFFSET $5",
		userID, q, status, size, (page-1)*size)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var out []OrderRow
	for rows.Next() {
		var r OrderRow
		if err := rows.Scan(&r.OrderNo, &r.ProductName, &r.Quantity, &r.TotalPrice, &r.Status, &r.CreatedAt); err == nil {
			out = append(out, r)
		}
	}
	return out, total, nil
}

// GetOrder 订单详情
func (s *PostgresStore) GetOrder(ctx context.Context, userID int64, orderNo string) (OrderDetail, error) {
	var o OrderDetail
	err := s.pool.QueryRow(ctx,
		"SELECT o.order_no, p.name, o.quantity, o.total_price, o.status, "+
			"to_char(o.created_at,'YYYY-MM-DD HH24:MI:SS'), "+
			"to_char(o.paid_at,'YYYY-MM-DD HH24:MI:SS'), to_char(o.shipped_at,'YYYY-MM-DD HH24:MI:SS'), to_char(o.cancelled_at,'YYYY-MM-DD HH24:MI:SS') "+
			"FROM orders o JOIN products p ON o.product_id=p.id WHERE o.order_no=$1 AND o.user_id=$2",
		orderNo, userID).
		Scan(&o.OrderNo, &o.ProductName, &o.Quantity, &o.TotalPrice, &o.Status, &o.CreatedAt, &o.PaidAt, &o.ShippedAt, &o.CancelledAt)
	if err != nil {
		return o, ErrOrderNotFound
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

// AdminListProducts 后台商品列表（分页），返回列表和总数
func (s *PostgresStore) AdminListProducts(ctx context.Context, page, size int) ([]db.Product, int, error) {
	var total int
	if err := s.pool.QueryRow(ctx, "SELECT count(*) FROM products").Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := s.pool.Query(ctx,
		"SELECT id, name, category, price, stock, is_seckill FROM products ORDER BY id DESC LIMIT $1 OFFSET $2",
		size, (page-1)*size)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var out []db.Product
	for rows.Next() {
		var p db.Product
		if err := rows.Scan(&p.ID, &p.Name, &p.Category, &p.Price, &p.Stock, &p.IsSeckill); err == nil {
			out = append(out, p)
		}
	}
	return out, total, nil
}

// AdminCreateProduct 上架商品，返回新商品 ID
func (s *PostgresStore) AdminCreateProduct(ctx context.Context, name, category string, price, stock int, isSeckill bool) (int64, error) {
	var id int64
	err := s.pool.QueryRow(ctx,
		"INSERT INTO products(name, category, price, stock, is_seckill) VALUES($1,$2,$3,$4,$5) RETURNING id",
		name, category, price, stock, isSeckill).Scan(&id)
	return id, err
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
		            GREATEST((SELECT value::int FROM settings WHERE key='payment_timeout_seconds'), 0) -
		            EXTRACT(EPOCH FROM (now() - o.created_at))::int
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
