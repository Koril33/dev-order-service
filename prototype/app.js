const $=s=>document.querySelector(s), app=$('#app'), dialog=$('#dialog')
const paths={
bag:'M4 7h16l1 14H3L4 7ZM8 9V6a4 4 0 0 1 8 0v3',
search:'M17 10a7 7 0 1 1-14 0 7 7 0 0 1 14 0Zm-2 5 6 6',
user:'M16 8a4 4 0 1 1-8 0 4 4 0 0 1 8 0ZM4 21a8 7 0 0 1 16 0',
order:'M5 3h14v19l-4-2-3 2-3-2-4 2ZM9 8h6m-6 5h5',
flash:'M14 2 4 14h7l-1 8 10-13h-7Z',
plus:'M5 12h14M12 5v14',close:'m6 6 12 12M6 18 18 6',back:'M20 12H4m7-7-7 7 7 7',
home:'M3 10 12 3l9 7v11h-6v-7H9v7H3Z',
box:'M3 7 12 2l9 5v10l-9 5-9-5ZM3 7l9 5 9-5m-9 5v10M7 5l10 5',
stock:'M2 7h20v4H2zm2 4v10h16V11M9 15h6',
chart:'M4 21V10h3v11zm7 0V3h3v18zm7 0V7h3v14z',
settings:'M3 7h4m4 0h10M3 17h10m4 0h4M7 5h4v4H7zm6 10h4v4h-4z',
copy:'M9 9h11v12H9zM5 15H3V3h11v2',check:'m4 12 5 5L20 6'}
const icon=n=>`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="${paths[n]}"/></svg>`
const esc=s=>String(s??'').replaceAll('&','&amp;').replaceAll('<','&lt;').replaceAll('>','&gt;').replaceAll('"','&quot;').replaceAll("'",'&#39;')
const money=v=>'¥'+Number(v).toLocaleString('zh-CN')
const cats=['全部','数码','家居','出行','运动','图书','生活']
const seed=[
[13,'无线降噪耳机','头戴式 · 40 小时续航',899,1,36,1199],
[3,'复古拍立得','即时成像 · 经典方画幅',699,1,42],
[7,'随行保温瓶','森林绿 · 500 mL',159,3,63],
[2,'极简腕表','雾白表带 · 轻盈贴腕',499,3,8],
[4,'阅读台灯','哑光深灰 · 多角度调节',199,2,58],
[20,'气垫跑鞋','透气网面 · 轻量缓震',599,4,3,799],
[5,'无线薄膜键盘','紧凑布局 · 低噪按键',399,1,20],
[16,'软包单人椅','米白色 · 实木椅脚',1280,2,0],
[15,'智能音箱','环绕声场 · 织物外壳',299,1,32],
[10,'牛奶与蜂蜜','英文原版 · 诗歌集',89,5,33],
[11,'拿铁咖啡双杯券','双人分享 · 线下兑换',48,6,60],
[17,'轻量训练鞋','炭黑 · 灵活支撑',459,4,12,599],
[14,'智能运动手表','全天候运动记录',1299,4,18],
[21,'真无线蓝牙耳机','入耳式 · 便携充电盒',359,1,48],
[23,'复古系带皮鞋','墨绿色 · 牛皮鞋面',689,3,7],
[8,'竞速跑鞋','烈焰红 · 弹力中底',699,4,35],
[12,'有线监听耳机','银灰色 · 细腻音质',799,1,28],
[19,'轻量跑步鞋','海蓝色 · 透气鞋面',399,4,20],
[0,'桌面无线耳机','黑色 · 柔软耳垫',399,1,13],
[1,'便携头戴耳机','可调头梁 · 立体声',259,1,21]]
const products=seed.map(([id,name,desc,price,c,stock,old])=>({id,name,desc,price,cat:cats[c],stock,old,images:['images/'+id+'.jpg'],state:'上架'}))
const initial={name:'商城',logo:'',mode:'图文',user:'林晓',balance:3000,timeout:900,products,cart:{13:1,7:1},orders:[],address:'林晓　138 **** 6521　上海市徐汇区衡山路 88 号'}
const key='store-ui-demo-v1'
let s=initial
try{s=JSON.parse(localStorage.getItem(key))||initial}catch{}
const save=()=>{try{localStorage.setItem(key,JSON.stringify(s))}catch{toast('浏览器存储不足，更改只在当前页面有效')}}
const product=id=>s.products.find(x=>String(x.id)===String(id))
const active=x=>(!x.start||Date.parse(x.start)<=Date.now())&&(!x.finish||Date.parse(x.finish)>Date.now())
const current=x=>x&&x.old>x.price&&!active(x)?{...x,price:x.old,old:0}:x
const duration=()=>s.timeout%60?s.timeout+' 秒':s.timeout/60+' 分钟'
const localTime=t=>new Date(t-new Date().getTimezoneOffset()*60000).toISOString().slice(0,16)
function countdown(x){let n=Math.max(0,Math.floor((Date.parse(x.finish)-Date.now())/1000));return [Math.floor(n/3600),Math.floor(n/60)%60,n%60].map(y=>String(y).padStart(2,'0')).join(':')}
const lines=cart=>Object.entries(cart).map(([id,q])=>({...current(product(id)),q})).reverse()
const total=items=>items.reduce((a,x)=>a+x.price*x.q,0)
const now=()=>Date.now()
if(s===initial){
s.products.filter(x=>x.old).forEach(x=>{x.start=localTime(now()-3600000);x.finish=localTime(now()+86400000)})
s.orders=[{13:1,7:1},{5:1},{4:1},{20:1},{7:2},{2:1},{15:1},{3:1}].map((cart,i)=>({id:10086-i,items:lines(cart),user:['林晓','周宁','林晓','许安','林晓','林晓','陈晨','林晓'][i],time:now()-[2,6,18,152,1600,2600,4200,5800][i]*60000,end:now()+780000,status:[0,1,1,2,2,3,2,2][i]}));save()}
let route='',id='',q='',filter='全部',sort='',page=1,status=-1,qty=1,skip=new Set(),timer,toastTimer,adminQ='',draft,editImages=[],logo='',homeScroll=0
const go=hash=>{dialog.close();if(location.hash==='#'+hash)render();else location.hash=hash}
function toast(msg){clearTimeout(toastTimer);$('#toast').textContent=msg;toastTimer=setTimeout(()=>$('#toast').textContent='',2400)}
const btn=(name,action,cls='')=>`<button type="button" class="${cls}" onclick="${action}">${name}</button>`
const link=(text,target,cls='')=>`<a class="${cls}" href="#${target}">${text}</a>`
const ico=(n,label,act)=>`<button type="button" class="icon" aria-label="${label}" title="${label}" onclick="${act}">${icon(n)}</button>`
const tag=(name,color='')=>`<span class="tag ${color}">${name}</span>`
const head=(title,sub='',more='')=>`<div class="spread heading"><div><h1>${title}</h1>${sub?`<p class="sub">${sub}</p>`:''}</div>${more}</div>`
const pic=(x,cls='thumb')=>`<img class="${cls}" alt="${esc(x.name)}" src="${x.images[0]||'images/0.jpg'}" style="object-position:50% ${x.id===13?'68':x.id===3?'60':'50'}%">`
const empty=(msg,t='逛逛商品',act="go('home')")=>`<div class="stack empty">${icon('bag')}<h2>${msg}</h2>${btn(t,act)}</div>`
function modal(title,body){dialog.innerHTML=`<div class="stack"><div class="spread"><h2>${title}</h2>${ico('close','关闭','dialog.close()')}</div>${body}</div>`;if(!dialog.open)dialog.showModal()}
const brand=(b=s)=>`<div class="brand">${b.logo&&b.mode!='纯文字'?`<img src="${b.logo}" alt="${esc(b.name)}">`:''}${!b.logo||b.mode!='仅标识'?`<span>${esc(b.name)}</span>`:''}</div>`
const tabs=(items,mobile=false)=>`<nav class="${mobile?'mobile bottomnav':''}">${items.map(([r,t,n])=>link((mobile?icon(n):'')+t,r,r===route?'active':'')).join('')}</nav>`
function shell(body){
let count=Object.values(s.cart).reduce((a,b)=>a+b,0)
return `<header><div class="wrap">${link(brand(),'home')}${tabs([['home','全部商品'],['sale','限时秒杀'],['orders','我的订单']])}<div class="tools">${ico('search','搜索商品','searchBox()')}${link(icon('bag')+'<span class="desktop">购物车</span>'+(count?'<b>'+count+'</b>':''),'cart','btn cart')}${s.user?btn(esc(s.user[0]),'account()','avatar plain'):link('登录','login')}</div></div></header>
<main class="wrap">${body}</main><footer><div class="wrap spread"><span>${esc(s.name)}　·　静态体验版</span><div class="row">${link('管理后台 ↗','admin')}　${btn('重置演示','resetDemo()','plain')}</div></div></footer>
${['detail','cart','checkout'].includes(route)?'':tabs([['home','首页','home'],['sale','秒杀','flash'],['cart','购物车','bag'],['orders','订单','order'],['me','我的','user']],true)}`}
function account(){modal(esc(s.user),`<p>可用余额　${money(s.balance)}</p>${link('个人中心','me','btn')}${link('管理后台 ↗','admin','btn')}${btn('退出登录',"s.user='';save();go('login')",'plain')}`)}
function resetDemo(){modal('恢复初始演示数据？','<p>本浏览器中的模拟订单、商品与品牌修改将清除。</p>'+btn('确认重置',"localStorage.removeItem(key);location.hash='home';location.reload()",'primary'))}
function searchBox(){modal('搜索商品',`<form class="stack" onsubmit="event.preventDefault();q=this.keyword.value.trim();filter='全部';page=1;go('home')"><input autofocus name="keyword" placeholder="输入商品名、分类或关键词" value="${esc(q)}"><button class="primary">搜索</button></form>`)}
function clearSearch(){q='';filter='全部';sort='';page=1;render()}
const promo=x=>x.old>x.price
const available=x=>x.state==='上架'&&x.stock>0
const amount=x=>`<span class="${promo(x)?'sale':''}">${money(x.price)}</span>${promo(x)?'<del>'+money(x.old)+'</del>':''}`
function listing(){
let sale=route==='sale',items=s.products.map(current).filter(x=>x.state==='上架'&&(!sale||promo(x))&&(filter==='全部'||x.cat===filter)&&(x.name+x.cat+x.desc).toLowerCase().includes(q.toLowerCase()))
if(sort)items.sort((a,b)=>sort==='价格升序'?a.price-b.price:sort==='价格降序'?b.price-a.price:sort==='库存最多'?b.stock-a.stock:0)
let controls=`<div class="filters">${cats.map(c=>btn(c,`filter='${c}';page=1;render()`,filter===c?'dark':'')).join('')}<select aria-label="排序" class="sort" onchange="sort=this.value;page=1;render()"><option value="">默认排序</option>${['价格升序','价格降序','库存最多'].map(v=>`<option ${sort===v?'selected':''}>${v}</option>`).join('')}</select></div>`
return head(sale?'限时秒杀':q?'搜索结果':'全部商品',sale?'精选限量好物，每人限购 1 件':q?`“${esc(q)}” · ${items.length} 件商品　${btn('清空搜索','clearSearch()','link')}`:'精选日常好物，简单生活之选',controls)+
(items.length?`<div class="grid">${items.slice((page-1)*12,page*12).map(x=>`<article class="card">
<a class="photo" href="#detail/${x.id}">${pic(x,'')}${!x.stock?tag('已售罄'):promo(x)?tag(icon('flash')+'限时秒杀','warm'):x.stock<6?tag('仅剩 '+x.stock+' 件','gold'):''}</a>
<div class="spread"><div class="fill"><h3>${link(esc(x.name),'detail/'+x.id)}</h3><p class="cut">${esc(x.desc)}</p></div>${x.stock?`<button class="quick" aria-label="快速购买${esc(x.name)}" title="快速购买" onclick="quick(${x.id})">${icon('plus')}</button>`:''}</div><div class="price">${amount(x)}</div></article>`).join('')}</div>
${items.length>12?`<div class="row" style="justify-content:center;margin-top:40px">${Array.from({length:Math.ceil(items.length/12)},(_,i)=>btn(i+1,`page=${i+1};render();scrollTo(0,0)`,page===i+1?'dark':'')).join('')}</div>`:''}`:empty('没有找到相关商品','清空筛选','clearSearch()'))}
const step=(x,n,fn)=>promo(x)?'1 件 · 每人限购 1 件':`<span class="step">${btn('−',fn+'('+ (n-1)+')')}<input aria-label="数量" type="number" min="1" max="${x.stock}" value="${n}" onchange="${fn}(+this.value)">${btn('+',fn+'('+(n+1)+')')}</span>`
function changeQty(n){qty=Math.min(product(id).stock,Math.max(1,Math.floor(n)||1));render()}
function detail(){
let x=current(product(id))
if(!x||x.state!=='上架')return empty('商品已下架')
return `<div class="row muted" style="margin-bottom:22px">${link('全部商品','home')} / ${x.cat} / ${esc(x.name)}</div><div class="detail">
<div class="stack">${pic(x,'hero')}${x.images.length>1?`<div class="row">${x.images.map(src=>`<button onclick="$('.hero').src=this.firstChild.src"><img class="thumb" src="${src}" alt="切换商品图"></button>`).join('')}</div>`:''}</div>
<div class="stack">${promo(x)?'<div>'+tag(icon('flash')+' 限时秒杀','warm')+(x.finish?'　<small>距结束 <b id="remaining">'+countdown(x)+'</b></small>':'')+'</div>':''}<h1>${esc(x.name)}</h1><p class="sub">${esc(x.desc)}</p><div class="big">${amount(x)}</div><hr>
<div class="spread"><p>购买数量</p>${x.stock?step(x,qty,'changeQty'):'已售罄'}</div>
<div class="spread"><p>库存</p>剩余 ${x.stock} 件</div><hr><div class="spread"><h3>合计</h3><h2>${money(qty*x.price)}</h2></div>
<div class="row buybar" style="flex-wrap:nowrap">${x.stock?btn(promo(x)?'立即抢购':'立即购买',`go('checkout/${x.id}')`,'primary wide')+btn('加入购物车',`addCart(${x.id})`,'wide'):'<button class="wide" disabled>已售罄</button>'}</div>
<small>提交订单后请在 ${duration()}内完成支付。支持账户余额模拟支付。</small></div></div>`}
function addCart(i){let x=current(product(i));s.cart[i]=Math.min((s.cart[i]||0)+qty,promo(x)?1:x.stock);skip.delete(i);save();render();modal('已加入购物车',item(x)+link('查看购物车','cart','btn primary')+btn('继续逛逛',"go('home')",'plain'))}
const item=x=>`<div class="item">${pic(x)}<div class="fill"><h3>${esc(x.name)}</h3><small>${money(x.price)} × ${x.q||1}</small></div><strong>${money(x.price*(x.q||1))}</strong></div>`
function quick(i){qty=1;modal('确认订单',item(current(product(i)))+`<p>提交后需在 ${duration()}内完成余额支付。</p>`+btn('去确认订单',`go('checkout/${i}')`,'primary'))}
function changeCart(i,n){s.cart[i]=Math.min(product(i).stock,Math.max(1,Math.floor(n)||1));save();render()}
const chosen=()=>lines(s.cart).filter(x=>!skip.has(x.id)&&available(x))
function cart(){
let all=lines(s.cart),sel=chosen()
return head('购物车','共 '+all.length+' 款商品',link('继续购物 →','home'))+(!all.length?empty('购物车还是空的'):`<div class="split"><div class="stack panel">${all.map(x=>`<div class="item"><input type="checkbox" aria-label="选择${esc(x.name)}" ${!available(x)?'disabled':skip.has(x.id)?'':'checked'} onchange="skip.has(${x.id})?skip.delete(${x.id}):skip.add(${x.id});render()">${pic(x)}<div class="fill"><h3>${esc(x.name)}</h3><p>${money(x.price)}</p></div>${available(x)?step(x,x.q,`n=>changeCart(${x.id},n)`.replace(/^(.+)$/,'($1)')):tag('已失效')}${ico('close','移除',`removeItem(${x.id})`)}</div>`).join('<hr>')}</div>
<div class="panel soft stack sticky"><h2>订单摘要</h2><p>已选 ${sel.reduce((a,x)=>a+x.q,0)} 件</p><hr><div class="spread">合计 <h2>${money(total(sel))}</h2></div><div class="buybar">${sel.length?link('去结算','checkout','btn primary wide'):'<button disabled class="wide">请选择商品</button>'}</div></div></div>`)}
function removeItem(i){let n=s.cart[i];delete s.cart[i];save();render();modal('已移除商品',btn('撤销移除',`s.cart[${i}]=${n};save();dialog.close();render()`)+btn('完成','dialog.close()','primary'))}
const purchase=()=>id?lines({[id]:qty}):chosen()
function checkout(){
let items=purchase()
if(!items.length||items.some(x=>!available(x)))return empty('暂无可结算商品')
return head('确认订单','',link('← 返回修改',id?'detail/'+id:'cart'))+`<div class="split"><div class="stack">
<div class="panel stack"><div class="spread"><h2>收货地址</h2>${btn('更换','address()','link')}</div><div class="fill">${esc(s.address)}</div></div>
<div class="panel stack"><h2>商品清单</h2>${items.map(item).join('<hr>')}</div>
<div class="panel stack"><h2>支付方式</h2><label class="row"><input type="radio" checked>账户余额 · 模拟支付（可用 ${money(s.balance)}）</label></div></div>
<div class="panel stack soft sticky"><h2>订单摘要</h2><div class="spread">商品总额 <b>${money(total(items))}</b></div><div class="spread">运费 <b>¥0</b></div><hr><div class="spread">应付 <span class="big">${money(total(items))}</span></div>
<div class="buybar">${btn('提交订单','submitOrder()','wide primary')}</div><small>提交后请于 ${duration()}内付款，超时订单将自动取消。此处不会扣款。</small></div></div>`}
function address(){modal('修改模拟收货地址',`<form class="stack" onsubmit="event.preventDefault();s.address=this.addr.value;save();dialog.close();render()"><label>收件人、电话与详细地址<textarea name="addr" required>${esc(s.address)}</textarea></label><p>仅用于演示，请勿填写真实个人信息。</p><button class="primary">保存地址</button></form>`)}
function submitOrder(){
let items=purchase()
if(items.some(x=>x.q>x.stock||promo(x)&&x.q>1))return toast('库存或限购已变化，请返回调整')
let o={id:s.orders[0].id+1,items,user:s.user,time:now(),end:now()+s.timeout*1000,status:0,address:s.address}
items.forEach(x=>{product(x.id).stock-=x.q;if(!id)delete s.cart[x.id]})
s.orders.unshift(o);save();go('order/'+o.id)}
const stages=['待支付','待发货','已发货','已取消','已完成']
const badge=o=>tag(stages[o.status],['gold','blue','green','','green'][o.status])
const date=t=>new Date(t).toLocaleString('zh-CN',{hour12:false})
const remain=o=>Math.max(0,Math.ceil((o.end-now())/1000))
const clock=o=>[Math.floor(remain(o)/60),remain(o)%60].map(x=>String(x).padStart(2,'0')).join(':')
const order=i=>s.orders.find(o=>o.id==i)
function cancel(o,reason){o.status=3;o.reason=reason;o.closed=now();o.items.forEach(x=>product(x.id).stock+=x.q);save()}
let campaignKey=''
function tick(){
let next=s.products.filter(x=>x.old&&active(x)).map(x=>x.id).join(',')
if(campaignKey!==next&&['detail','sale','home','cart','checkout'].includes(route)){if(campaignKey){qty=1;render();toast('活动已变更，请核对价格')}}
campaignKey=next
if($('#remaining'))$('#remaining').textContent=countdown(product(id))
let dirty=false
s.orders.forEach(o=>{
if(!o.status&&!remain(o)){cancel(o,'超时未支付');dirty=true}
if(o.status===1&&o.paid&&now()-o.paid>=8000){o.status=2;o.shipped=now();save();dirty=true}})
document.querySelectorAll('[data-clock]').forEach(el=>el.textContent=clock(order(el.dataset.clock)))
if(dirty&&['orders','order','admin','manage','track','me'].includes(route))render()
}
function recharge(need=100){modal('模拟充值',`<form class="stack" onsubmit="event.preventDefault();s.balance+=Number(this.sum.value);save();dialog.close();render();toast('充值成功，当前余额 '+money(s.balance))"><p>当前余额　${money(s.balance)}</p><div class="row">${[100,500,1000].map(n=>btn(money(n),`this.form.sum.value=${n}`)).join('')}</div><label>充值金额（元）<input type="number" required name="sum" min="1" max="1000000" value="${need}"></label><button class="primary">确认模拟充值</button></form>`)}
function pay(){
let o=order(id);if(!o||o.status||!remain(o)){tick();return toast('订单状态已更新')}
let due=total(o.items)-s.balance
if(due>0)return modal('余额不足',`<p>当前余额 ${money(s.balance)}，还需充值 ${money(due)}。充值后请再次确认支付。</p>`+btn('模拟充值 '+money(due),'recharge('+due+')','primary'))
s.balance-=total(o.items);o.status=1;o.paid=now();save();render();toast('支付成功，正在准备发货')}
function askCancel(){modal('确认取消订单？','<p>取消后将释放库存，此订单不能再付款。</p>'+btn('保留订单','dialog.close()','primary')+btn('确认取消',"if(!order(id).status)cancel(order(id),'用户取消');dialog.close();render()"))}
function again(){let unavailable=false;order(id).items.forEach(x=>{let p=product(x.id);if(available(p)){s.cart[x.id]=Math.min(x.q,promo(p)?1:p.stock);skip.delete(x.id)}else unavailable=true});save();go('cart');if(unavailable)toast('已跳过售罄或下架商品')}
const statusTabs=()=>`<div class="row tabs">${['全部',...stages].map((v,i)=>btn(v,`status=${i-1};render()`,status===i-1?'active':'')).join('')}</div>`
function filtered(admin){return s.orders.filter(o=>(!admin||!fromDate||o.time>=new Date(fromDate+'T00:00:00').getTime())&&(admin||o.user===s.user)&&(status<0||o.status===status)&&(o.id+o.user+o.items.map(x=>x.name).join('')).includes(adminQ))}
const finder=()=>`<form class="row" onsubmit="event.preventDefault();adminQ=this.keyword.value.trim();render()"><input name="keyword" placeholder="搜索订单号、商品或买家" value="${esc(adminQ)}"><button aria-label="搜索">${icon('search')}</button></form>`
function orders(){
return head('我的订单','',finder())+`<div class="stack">${statusTabs()}${filtered(false).map(o=>`<article class="panel stack"><div class="spread"><div class="row"><b>#${o.id}</b><small>${date(o.time)}</small></div>${badge(o)}</div><hr>${o.items.map(item).join('')}<hr><div class="spread"><strong>合计　${money(total(o.items))}</strong><div class="row">${!o.status?`<span data-clock="${o.id}">${clock(o)}</span>`:''}${link(o.status?'查看详情':'去支付','order/'+o.id,'btn '+(o.status?'':'primary'))}</div></div></article>`).join('')||empty('暂无符合条件的订单','查看全部',"status=-1;adminQ='';render()")}</div>`}
function detailOrder(admin=false){
let o=order(id);if(!o)return empty('订单不存在')
let price=money(total(o.items)),st=o.status
let events=[['下单成功',o.time],...(st===3?[[o.reason||'已取消',o.closed]]:st?[['余额支付成功',o.paid],...(st>=2?[['已发货',o.shipped]]:[]),...(st===4?[['已确认收货',o.done]]:[])]:[])]
return head('订单详情',`#${o.id}　${btn(icon('copy')+' 复制订单号',`navigator.clipboard.writeText('${o.id}').then(()=>toast('已复制')).catch(()=>toast('订单号 ${o.id}'))`,'plain')}`,link('← 返回订单',admin?'manage':'orders'))+
`<div class="stack"><div class="panel spread soft"><div><h2>${['等待支付','支付成功，正在准备发货','商品已发货','订单已取消','订单已完成'][st]}</h2><p class="sub">${st===0?'请在 '+date(o.end)+' 前完成付款':st===3?o.reason||'已关闭':date(o.time)+' 下单'}</p></div>${st?badge(o):`<div><small>剩余支付时间</small><div class="big" data-clock="${o.id}">${clock(o)}</div></div>`}</div>
<div class="split"><div class="stack"><div class="panel stack"><h2>商品信息</h2>${o.items.map(item).join('')}${o.address?'<hr><p>'+esc(o.address)+'</p>':''}</div>
<div class="panel stack"><h2>订单进度</h2>${events.map(([v,t])=>`<div class="spread"><span>${icon('check')}　${v}</span><small>${t?date(t):''}</small></div>`).join('')}${admin?'<hr><details><summary>技术追踪</summary><p>离线原型未接入消息队列或 Trace，暂无采集数据。</p></details>':''}</div></div>
<div class="panel stack"><h2>支付信息</h2><div class="spread">商品总额 <b>${price}</b></div><div class="spread">${admin?'买家':'账户余额'} <b>${admin?esc(o.user):money(s.balance)}</b></div><hr><div class="spread">${st===0?'应付金额':st===3?'订单金额':'实付金额'}<span class="big">${price}</span></div>
${admin?'':!st?btn('余额支付 '+price,'pay()','primary wide')+btn('取消订单','askCancel()','plain'):st===2?btn('确认收货','order(id).status=4;order(id).done=now();save();render()','primary'):st===1?link('继续购物','home','btn'):btn('再次购买','again()','primary')}</div></div></div>`}
function me(){return head('个人中心','',link('管理后台 ↗','admin','btn'))+`<div class="stack"><div class="two"><div class="panel stack"><h2>${esc(s.user)}</h2><p>演示管理员</p>${btn('退出登录',"s.user='';save();go('login')")}</div><div class="panel stack soft"><span>可用余额</span><div class="big">${money(s.balance)}</div>${btn('模拟充值','recharge()','primary')}</div></div><div class="spread"><h2>我的订单</h2>${link('查看全部 →','orders')}</div><div class="four">${stages.slice(0,4).map((v,i)=>btn(v+'　'+s.orders.filter(o=>o.user===s.user&&o.status===i).length,`go('orders/${i}')`,'wide')).join('')}</div><h2>最近订单</h2>${s.orders.filter(o=>o.user===s.user).slice(0,3).map(o=>link(item(o.items[0])+badge(o),'order/'+o.id,'panel stack')).join('')||empty('暂无订单')}</div>`}
function login(){
let reg=route==='register'
return `<div class="detail" style="align-items:center"><div class="desktop">${pic(product(3),'hero')}</div><form class="stack" style="max-width:390px;width:100%;margin:auto" onsubmit="event.preventDefault();s.user=this.nickname.value.trim()||'林晓';save();go(sessionStorage.backTo||'home');sessionStorage.removeItem('backTo')">${brand()}<h1>${reg?'创建账户':'欢迎回来'}</h1><p>静态模拟，请使用虚构信息。任意密码均可体验。</p><label>用户名<input name="nickname" required maxlength="18" value="${reg?'':'林晓'}"></label><label>演示密码<input type="password" autocomplete="off" required name="pwd"></label><label class="row"><input type="checkbox" onchange="this.form.pwd.type=this.checked?'text':'password'">显示密码</label><button class="primary wide">${reg?'注册并登录':'登录'}</button>${link(reg?'已有账号，去登录':'创建新账号',reg?'login':'register','link')}</form></div>`}
const sections=[['admin','概览','chart'],['manage','订单','order'],['goods','商品','box'],['stock','库存','stock'],['events','秒杀活动','flash'],['settings','设置','settings']]
function consoleShell(body){
return `<div class="admin"><aside>${brand()}${sections.map(([r,t,n])=>link(icon(n)+t,r,({edit:'goods',track:'manage'}[route]||route)===r?'active':'')).join('')}${link(icon('back')+'返回商城','home','bottom')}</aside><main>${body}</main></div>`}
function table(cols,rows){return `<div class="panel table"><table><thead><tr>${cols.map(c=>`<th class="${c[1]||''}">${c[0]}</th>`).join('')}</tr></thead><tbody>${rows.map(row=>`<tr>${row.map((c,i)=>`<td class="${cols[i][1]||''}">${c}</td>`).join('')}</tr>`).join('')||`<tr><td colspan="8">暂无匹配数据</td></tr>`}</tbody></table></div>`}
const orderTable=os=>table([['订单号'],['买家','desktop'],['商品','desktop'],['金额'],['状态'],['下单时间','desktop']],os.map(o=>[link('#'+o.id,'track/'+o.id,'link'),esc(o.user),esc(o.items[0].name)+(o.items.length>1?' 等 '+o.items.length+' 款':''),money(total(o.items)),badge(o),date(o.time)]))
function overview(){
let today=s.orders.filter(o=>o.time>=new Date().setHours(0,0,0,0))
let counts=Array.from({length:7},(_,i)=>{let d=new Date();d.setDate(d.getDate()+i-6);return [d.getMonth()+1+'/'+d.getDate(),s.orders.filter(o=>new Date(o.time).toDateString()===d.toDateString()).length]})
return head('运营概览',date(now()).split(' ')[0]+'　·　模拟数据',link('查看商城 ↗','home','btn'))+`<div class="stack"><div class="four">${[['商品总数',s.products.length,'goods'],['今日订单',today.length,'manage'],['待支付',s.orders.filter(o=>!o.status).length,'manage/0'],['今日订单实付',money(today.filter(o=>[1,2,4].includes(o.status)).reduce((a,o)=>a+total(o.items),0)),'manage']].map(([k,v,r])=>link(`<p>${k}</p><div class="big">${v}</div>`,r,'panel stack')).join('')}</div>
<div class="split"><div class="panel stack"><h2>近七日订单</h2><div class="plot">${counts.map(([d,n])=>`<div>${n}<i class="bar" style="height:${n*120/Math.max(1,...counts.map(x=>x[1]))+2}px"></i><small>${d}</small></div>`).join('')}</div></div>
<div class="panel stack"><h2>订单状态</h2>${stages.map((v,i)=>{let n=s.orders.filter(o=>o.status===i).length;return link(`<div class="spread">${v}<b>${n}</b></div><div class="progress"><i style="width:${100*n/s.orders.length}%"></i></div>`,'manage/'+i)}).join('')}</div></div>
<div class="spread"><h2>最新订单</h2>${link('全部订单 →','manage','link')}</div>${orderTable(s.orders.slice(0,5))}</div>`}
function exportOrders(){let rows=filtered(true).map(o=>[o.id,money(total(o.items)).replaceAll(',',''),stages[o.status],date(o.time)]),a=document.createElement('a');a.download='orders.csv';a.href=URL.createObjectURL(new Blob(['\ufeff订单号,金额,状态,时间\n'+rows.join('\n')],{type:'text/csv'}));a.click();setTimeout(()=>URL.revokeObjectURL(a.href),500)}
function manage(){return head('订单管理','',btn('导出筛选结果','exportOrders()'))+`<div class="stack"><div class="spread row" style="justify-content:space-between">${statusTabs()}<label class="row">起始日期<input type="date" value="${fromDate}" onchange="fromDate=this.value;render()"></label>${finder()}</div>${orderTable(filtered(true))}<small>共 ${filtered(true).length} 笔订单</small></div>`}
let fromDate='',catAdmin='',stockOnly=false
const options=(arr,val)=>arr.map(a=>`<option ${a===val?'selected':''}>${a}</option>`).join('')
function goods(){
let st=route==='stock',sale=route==='events',arr=s.products.filter(x=>(!sale||promo(x))&&(!adminQ||x.name.includes(adminQ))&&(!catAdmin||x.cat===catAdmin)&&(!stockOnly||x.stock<10))
return head(st?'库存管理':sale?'秒杀活动':'商品管理',sale?'当前为限量秒杀演示，每人限购一件。':'',st?'':link(icon('plus')+(sale?'添加活动商品':'添加商品'),'edit','btn primary'))+`<div class="stack"><div class="row"><form class="row" onsubmit="event.preventDefault();adminQ=this.keyword.value.trim();render()"><input name="keyword" placeholder="搜索商品名称" value="${esc(adminQ)}"><button>搜索</button></form><select aria-label="类别" onchange="catAdmin=this.value;render()"><option value="">全部分类</option>${options(cats.slice(1),catAdmin)}</select><label class="row"><input type="checkbox" ${stockOnly?'checked':''} onchange="stockOnly=this.checked;render()">仅看低库存</label></div>
${table([['商品'],['分类','desktop'],['价格','desktop'],['库存'],['销售状态','desktop'],['操作']],arr.map(x=>[`<div class="item"><span class="desktop">${pic(x)}</span>${esc(x.name)}</div>`,x.cat,amount(x),x.stock<10?tag(x.stock||'售罄','warm'):x.stock,tag(x.state,x.state==='上架'?'green':'')+(promo(x)?' '+tag(active(x)?'秒杀':Date.parse(x.start)>now()?'未开始':'已结束','warm'):''),st?btn('调整',`adjust(${x.id})`,'link'):link('编辑','edit/'+x.id,'link')]))}
<small>共 ${arr.length} 款商品</small></div>`}
function adjust(i){let x=product(i);modal('调整库存',`<form class="stack" onsubmit="event.preventDefault();product(${i}).stock=+this.count.value;save();dialog.close();render();toast('库存已更新')"><h3>${esc(x.name)}</h3><p>当前库存 ${x.stock} 件</p><label>调整后数量<input required type="number" min="0" name="count" value="${x.stock}"></label><label>调整原因<input required placeholder="例如 补货"></label><button class="primary">确认调整</button></form>`)}
function upload(file,cb){
if(!file)return
if(!['image/png','image/jpeg','image/webp'].includes(file.type)||file.size>2097152)return toast('请选择 2 MB 以内的 PNG、JPG 或 WebP 图片')
let reader=new FileReader();reader.onload=()=>{let img=new Image();img.onload=()=>cb(reader.result);img.onerror=()=>toast('图片无法读取');img.src=reader.result};reader.readAsDataURL(file)}
function gallery(){ $('#gallery').innerHTML=editImages.map((src,i)=>`<div><img class="hero" src="${src}" alt="商品图片"><div class="spread">${i?btn('设为主图',`editImages.unshift(...editImages.splice(${i},1));gallery()`,'link'):'主图'}${ico('close','移除',`editImages.splice(${i},1);gallery()`)}</div></div>`).join('')+`<label class="panel" style="cursor:pointer;text-align:center">＋ 添加图片<input type="file" accept="image/png,image/jpeg,image/webp" style="display:none" onchange="upload(this.files[0],src=>{editImages.push(src);gallery()})"></label>`}
function edit(){
draft=product(id)||{name:'',desc:'',images:[],stock:1,price:1,cat:'数码',state:'上架'}
let x=draft;editImages=x.images.slice()
return `<form id="editForm" onsubmit="event.preventDefault();storeProduct(this,event.submitter.value)">${head(id?'编辑商品':'添加商品','',`<div class="row">${link('取消','goods','btn')}<button value="草稿" formnovalidate>存为草稿</button><button class="primary" id="publish">${x.state==='下架'?'保存为下架':'保存并上架'}</button></div>`)}
<div class="split"><div class="stack"><section class="panel stack"><h2>基本信息</h2><label>商品名称<input required maxlength="50" name="titleText" value="${esc(x.name)}"></label><label>商品描述<textarea rows="3" name="desc">${esc(x.desc)}</textarea></label></section>
<section class="panel stack"><h2>商品图片</h2><div id="gallery" class="four"></div><small>建议方图，每张不超过 2 MB</small></section>
<section class="panel stack"><h2>价格与库存</h2><div class="two"><label>日常售价（元）<input name="price" required type="number" min="1" value="${x.old||x.price}"></label><label>库存<input required name="stock" type="number" min="0" value="${x.stock}"></label></div></section></div>
<div class="stack"><section class="panel stack"><h2>商品状态</h2>${['上架','下架'].map(v=>`<label class="row"><input type="radio" name="state" value="${v}" ${(x.state==='下架'?'下架':'上架')===v?'checked':''} onchange="$('#publish').textContent='${v==='上架'?'保存并上架':'保存为下架'}'">${v}</label>`).join('')}</section>
<section class="panel stack"><h2>分类</h2><label>所属分类<select name="category">${options(cats.slice(1),x.cat)}</select></label></section>
<section class="panel stack"><h2>秒杀设置</h2><label class="row"><input type="checkbox" name="sale" ${promo(x)?'checked':''} onchange="$('#promo').hidden=!this.checked">参与限时秒杀</label><div id="promo" ${promo(x)?'':'hidden'}><label>秒杀价（元）<input type="number" name="discount" min="1" value="${promo(x)?x.price:''}"></label><small>活动商品每人限购 1 件</small><label>开始时间<input type="datetime-local" name="start" value="${x.start||localTime(now())}"></label><label>结束时间<input type="datetime-local" name="finish" value="${x.finish||localTime(now()+86400000)}"></label></div></section></div></div></form>`}
function storeProduct(f,state){
let p=+f.price.value,d=+f.discount.value,sale=f.sale.checked
if(sale&&!(Date.parse(f.finish.value)>Date.parse(f.start.value)))return toast('结束时间应晚于开始时间')
if(!state&&sale&&(!d||d>=p))return toast('秒杀价应大于零且低于日常售价')
if(!state&&!editImages.length)return toast('请添加商品主图')
let x={id:id?+id:Math.max(...s.products.map(x=>x.id))+1,name:f.titleText.value.trim()||'未命名草稿',desc:f.desc.value,images:editImages,cat:f.category.value,stock:+f.stock.value,price:sale?d:p,old:sale?p:0,start:sale?f.start.value:'',finish:sale?f.finish.value:'',state:state||f.state.value}
if(id)s.products[s.products.indexOf(draft)]=x;else s.products.unshift(x)
save();go('goods');toast('商品已保存')}
function preview(){let f=$('#brandForm'),b={name:f.shop.value||'商城',logo,mode:f.mode.value};$('#preview').innerHTML=`<small>桌面导航</small><div class="panel spread">${brand(b)}${icon('bag')}</div><small>手机导航</small><div class="panel spread soft" style="max-width:320px">${brand(b)}${icon('user')}</div><small>页面标题</small><h3>${esc(b.name)} · 全部商品</h3>`}
function settings(){
logo=s.logo
return head('系统设置')+`<div class="split"><div class="stack"><form class="panel stack" id="brandForm" oninput="preview()" onsubmit="event.preventDefault();s.name=this.shop.value.trim()||'商城';s.mode=this.mode.value;s.logo=logo;save();render();toast('品牌设置已更新')"><h2>商城外观</h2><label>商城名称<input required maxlength="24" name="shop" value="${esc(s.name)}"></label><label>上传 Logo<input type="file" accept="image/png,image/jpeg,image/webp" onchange="upload(this.files[0],src=>{logo=src;preview()})"></label><div class="spread"><small>支持 PNG、JPG、WebP，最大 2 MB</small>${btn('移除图片',"logo='';preview()",'link')}</div><label>显示方式<select name="mode">${options(['图文','纯文字','仅标识'],s.mode)}</select></label><div class="row"><button class="primary">保存品牌</button>${btn('放弃修改','render()')}${btn('恢复默认',`if(confirm('恢复默认外观？保存后生效。')){this.form.shop.value='商城';this.form.mode.value='图文';logo='';preview()}`,'plain')}</div></form>
<form class="panel stack" onsubmit="event.preventDefault();s.timeout=+this.seconds.value;save();toast('已保存，新订单生效')"><h2>支付设置</h2><label>付款时限（秒）<input type="number" required name="seconds" min="5" max="86400" value="${s.timeout}"></label><button>保存支付设置</button></form></div>
<section class="panel stack sticky"><h2>品牌预览</h2><div id="preview" class="stack"></div>${link('查看商城 ↗','home','link')}${btn('重置所有演示数据','resetDemo()')}</section></div>`}
const shopPages={home:listing,sale:listing,cart,detail,checkout,orders,order:detailOrder,me,login,register:login}
const adminPages={admin:overview,manage,goods,stock:goods,events:goods,settings,edit,track:()=>detailOrder(true)}
function render(){
document.title=s.name+' · '+(adminPages[route]?'管理后台':'商城')
app.innerHTML=adminPages[route]?consoleShell(adminPages[route]()):shell((shopPages[route]||listing)())
if(route==='edit')gallery()
if(route==='settings')preview()
}
function navigate(){
dialog.close()
let prev=route
if(prev==='home'||prev==='sale')homeScroll=scrollY
;[route,id='']=(location.hash.slice(1)||'home').split('/')
if(!s.user&&!['home','sale','detail','login','register','cart'].includes(route)){sessionStorage.backTo=location.hash.slice(1);return go('login')}
if(route==='detail')qty=1
if(route==='orders'||route==='manage'){if(!['order','track'].includes(prev)){status=id?+id:-1;adminQ=''}}
if(['stock','goods','events'].includes(route)){adminQ='';stockOnly=false;catAdmin=''}
if(['home','sale'].includes(route)&&prev!== 'detail'&&prev!==route){filter='全部';page=1;if(route==='sale')q=''}
render();scrollTo(0,prev==='detail'&&['home','sale'].includes(route)?homeScroll:0)
}
history.scrollRestoration='manual'
window.onhashchange=navigate
navigate();tick();setInterval(tick,1000)
