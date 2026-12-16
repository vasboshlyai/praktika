// Производственная практика. Проект «Банк Онлайн».
// Автор: Костенников Артем Игоревич, группа ВЕБ-51
package main

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"fmt"
	"html/template"
	"log"
	"math"
	"math/big"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	_ "github.com/lib/pq"
	"golang.org/x/crypto/bcrypt"
)

type User struct {
	ID       int64
	FullName string
	Role     string
}

type Account struct {
	ID      int64
	Number  string
	Type    string
	Balance int64
	Status  string
}

type Op struct {
	ID     int64
	Date   time.Time
	Type   string
	From   string
	To     string
	Amount int64
	Outgo  bool
}

type AdminUser struct {
	ID       int64
	FullName string
	Phone    string
	Email    string
	Accounts int
}

type AdminAccount struct {
	ID      int64
	Number  string
	Owner   string
	Balance int64
	Status  string
}

type Page struct {
	User  *User
	Flash string
	Data  any
}

var (
	db   *sql.DB
	tpls *template.Template
)

func rub(v int64) string { return fmt.Sprintf("%d.%02d", v/100, v%100) }

func main() {
	var err error
	db, err = sql.Open("postgres", getenv("DATABASE_URL", "postgres://bank:bank@localhost:5432/bank?sslmode=disable"))
	if err != nil {
		log.Fatal(err)
	}
	for i := 0; i < 30; i++ {
		if err = db.Ping(); err == nil {
			break
		}
		time.Sleep(time.Second)
	}
	if err != nil {
		log.Fatal("БД недоступна: ", err)
	}
	tpls = template.Must(template.New("").Funcs(template.FuncMap{"rub": rub}).ParseGlob("templates/*.html"))
	seedAdmin()

	http.HandleFunc("/", dashboard)
	http.HandleFunc("/register", register)
	http.HandleFunc("/login", login)
	http.HandleFunc("/logout", logout)
	http.HandleFunc("/open", openAccount)
	http.HandleFunc("/transfer", transfer)
	http.HandleFunc("/deposit", deposit)
	http.HandleFunc("/history", history)
	http.HandleFunc("/admin", admin)
	http.HandleFunc("/admin/toggle", adminToggle)

	addr := ":" + getenv("PORT", "8080")
	log.Println("Сервер запущен на", addr)
	log.Fatal(http.ListenAndServe(addr, nil))
}

func getenv(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}

func seedAdmin() {
	var n int
	db.QueryRow(`SELECT count(*) FROM users WHERE role='admin'`).Scan(&n)
	if n > 0 {
		return
	}
	h, _ := bcrypt.GenerateFromPassword([]byte(getenv("ADMIN_PASSWORD", "admin123")), bcrypt.DefaultCost)
	_, err := db.Exec(`INSERT INTO users(full_name,phone,email,password_hash,role) VALUES('Администратор','+70000000000','admin@bank.local',$1,'admin')`, string(h))
	if err != nil {
		log.Println("seed admin:", err)
	}
}

func render(w http.ResponseWriter, name string, p Page) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := tpls.ExecuteTemplate(w, name, p); err != nil {
		log.Println("template:", err)
	}
}

func currentUser(r *http.Request) *User {
	c, err := r.Cookie("sid")
	if err != nil {
		return nil
	}
	u := &User{}
	err = db.QueryRow(`SELECT u.id,u.full_name,u.role FROM sessions s JOIN users u ON u.id=s.user_id
		WHERE s.token=$1 AND s.expires_at>now()`, c.Value).Scan(&u.ID, &u.FullName, &u.Role)
	if err != nil {
		return nil
	}
	return u
}

func requireUser(w http.ResponseWriter, r *http.Request) *User {
	u := currentUser(r)
	if u == nil {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
	}
	return u
}

func newToken() string {
	b := make([]byte, 32)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func startSession(w http.ResponseWriter, uid int64) {
	t := newToken()
	exp := time.Now().Add(24 * time.Hour)
	db.Exec(`INSERT INTO sessions(token,user_id,expires_at) VALUES($1,$2,$3)`, t, uid, exp)
	http.SetCookie(w, &http.Cookie{Name: "sid", Value: t, Path: "/", Expires: exp, HttpOnly: true})
}

func genNumber() string {
	s := "40817810"
	for i := 0; i < 12; i++ {
		n, _ := rand.Int(rand.Reader, big.NewInt(10))
		s += n.String()
	}
	return s
}

func createAccount(uid int64, typ string) error {
	_, err := db.Exec(`INSERT INTO accounts(user_id,number,type) VALUES($1,$2,$3)`, uid, genNumber(), typ)
	return err
}

func parseAmount(s string) (int64, bool) {
	f, err := strconv.ParseFloat(strings.Replace(strings.TrimSpace(s), ",", ".", 1), 64)
	if err != nil || f <= 0 || f > 1e9 {
		return 0, false
	}
	return int64(math.Round(f * 100)), true
}

func register(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		render(w, "register.html", Page{})
		return
	}
	name := strings.TrimSpace(r.FormValue("full_name"))
	phone := strings.TrimSpace(r.FormValue("phone"))
	email := strings.TrimSpace(r.FormValue("email"))
	pass := r.FormValue("password")
	if name == "" || phone == "" || email == "" || len(pass) < 6 {
		render(w, "register.html", Page{Flash: "Заполните все поля, пароль не короче 6 символов"})
		return
	}
	h, _ := bcrypt.GenerateFromPassword([]byte(pass), bcrypt.DefaultCost)
	var id int64
	err := db.QueryRow(`INSERT INTO users(full_name,phone,email,password_hash) VALUES($1,$2,$3,$4) RETURNING id`,
		name, phone, email, string(h)).Scan(&id)
	if err != nil {
		render(w, "register.html", Page{Flash: "Телефон или email уже зарегистрирован"})
		return
	}
	createAccount(id, "current")
	startSession(w, id)
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func login(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		render(w, "login.html", Page{})
		return
	}
	var id int64
	var hash string
	err := db.QueryRow(`SELECT id,password_hash FROM users WHERE phone=$1 OR email=$1`, strings.TrimSpace(r.FormValue("login"))).Scan(&id, &hash)
	if err != nil || bcrypt.CompareHashAndPassword([]byte(hash), []byte(r.FormValue("password"))) != nil {
		render(w, "login.html", Page{Flash: "Неверный логин или пароль"})
		return
	}
	startSession(w, id)
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie("sid"); err == nil {
		db.Exec(`DELETE FROM sessions WHERE token=$1`, c.Value)
	}
	http.SetCookie(w, &http.Cookie{Name: "sid", Value: "", Path: "/", MaxAge: -1})
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

func userAccounts(uid int64) []Account {
	rows, err := db.Query(`SELECT id,number,type,balance,status FROM accounts WHERE user_id=$1 ORDER BY id`, uid)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var res []Account
	for rows.Next() {
		var a Account
		rows.Scan(&a.ID, &a.Number, &a.Type, &a.Balance, &a.Status)
		res = append(res, a)
	}
	return res
}

func dashboard(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	u := requireUser(w, r)
	if u == nil {
		return
	}
	render(w, "dashboard.html", Page{User: u, Flash: r.URL.Query().Get("msg"), Data: userAccounts(u.ID)})
}

func openAccount(w http.ResponseWriter, r *http.Request) {
	u := requireUser(w, r)
	if u == nil || r.Method != http.MethodPost {
		return
	}
	typ := r.FormValue("type")
	if typ != "savings" {
		typ = "current"
	}
	createAccount(u.ID, typ)
	http.Redirect(w, r, "/?msg=Счёт открыт", http.StatusSeeOther)
}

func deposit(w http.ResponseWriter, r *http.Request) {
	u := requireUser(w, r)
	if u == nil || r.Method != http.MethodPost {
		return
	}
	amt, ok := parseAmount(r.FormValue("amount"))
	acc, _ := strconv.ParseInt(r.FormValue("account"), 10, 64)
	if !ok {
		http.Redirect(w, r, "/?msg=Неверная сумма", http.StatusSeeOther)
		return
	}
	tx, _ := db.Begin()
	defer tx.Rollback()
	res, err := tx.Exec(`UPDATE accounts SET balance=balance+$1 WHERE id=$2 AND user_id=$3 AND status='active'`, amt, acc, u.ID)
	if err != nil {
		http.Redirect(w, r, "/?msg=Ошибка", http.StatusSeeOther)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		http.Redirect(w, r, "/?msg=Счёт недоступен", http.StatusSeeOther)
		return
	}
	tx.Exec(`INSERT INTO transactions(to_account_id,amount,type) VALUES($1,$2,'deposit')`, acc, amt)
	tx.Commit()
	http.Redirect(w, r, "/?msg=Счёт пополнен", http.StatusSeeOther)
}

func transfer(w http.ResponseWriter, r *http.Request) {
	u := requireUser(w, r)
	if u == nil {
		return
	}
	accs := userAccounts(u.ID)
	if r.Method == http.MethodGet {
		render(w, "transfer.html", Page{User: u, Data: accs})
		return
	}
	fail := func(m string) { render(w, "transfer.html", Page{User: u, Data: accs, Flash: m}) }
	amt, ok := parseAmount(r.FormValue("amount"))
	from, _ := strconv.ParseInt(r.FormValue("from"), 10, 64)
	toNum := strings.TrimSpace(r.FormValue("to"))
	if !ok {
		fail("Неверная сумма")
		return
	}
	tx, err := db.Begin()
	if err != nil {
		fail("Ошибка БД")
		return
	}
	defer tx.Rollback()

	var bal int64
	var st string
	err = tx.QueryRow(`SELECT balance,status FROM accounts WHERE id=$1 AND user_id=$2 FOR UPDATE`, from, u.ID).Scan(&bal, &st)
	if err != nil {
		fail("Счёт списания не найден")
		return
	}
	if st != "active" {
		fail("Счёт списания заблокирован")
		return
	}
	var toID int64
	var toSt string
	err = tx.QueryRow(`SELECT id,status FROM accounts WHERE number=$1 FOR UPDATE`, toNum).Scan(&toID, &toSt)
	if err != nil {
		fail("Счёт получателя не найден")
		return
	}
	if toID == from {
		fail("Нельзя перевести на тот же счёт")
		return
	}
	if toSt != "active" {
		fail("Счёт получателя заблокирован")
		return
	}
	if bal < amt {
		fail("Недостаточно средств")
		return
	}
	tx.Exec(`UPDATE accounts SET balance=balance-$1 WHERE id=$2`, amt, from)
	tx.Exec(`UPDATE accounts SET balance=balance+$1 WHERE id=$2`, amt, toID)
	tx.Exec(`INSERT INTO transactions(from_account_id,to_account_id,amount,type) VALUES($1,$2,$3,'transfer')`, from, toID, amt)
	if err := tx.Commit(); err != nil {
		fail("Ошибка выполнения перевода")
		return
	}
	http.Redirect(w, r, "/history?msg=Перевод выполнен", http.StatusSeeOther)
}

func history(w http.ResponseWriter, r *http.Request) {
	u := requireUser(w, r)
	if u == nil {
		return
	}
	typ := r.URL.Query().Get("type")
	q := `SELECT t.id,t.created_at,t.type,COALESCE(f.number,'—'),COALESCE(a.number,'—'),t.amount,
	        (f.user_id=$1) AS outgo
	      FROM transactions t
	      LEFT JOIN accounts f ON f.id=t.from_account_id
	      LEFT JOIN accounts a ON a.id=t.to_account_id
	      WHERE (f.user_id=$1 OR a.user_id=$1) AND ($2='' OR t.type=$2)
	      ORDER BY t.created_at DESC LIMIT 100`
	rows, err := db.Query(q, u.ID, typ)
	if err != nil {
		http.Error(w, "Ошибка БД", 500)
		return
	}
	defer rows.Close()
	var ops []Op
	for rows.Next() {
		var o Op
		var out sql.NullBool
		rows.Scan(&o.ID, &o.Date, &o.Type, &o.From, &o.To, &o.Amount, &out)
		o.Outgo = out.Valid && out.Bool
		ops = append(ops, o)
	}
	render(w, "history.html", Page{User: u, Flash: r.URL.Query().Get("msg"), Data: ops})
}

func admin(w http.ResponseWriter, r *http.Request) {
	u := requireUser(w, r)
	if u == nil {
		return
	}
	if u.Role != "admin" {
		http.Error(w, "Доступ запрещён", http.StatusForbidden)
		return
	}
	var users []AdminUser
	rows, _ := db.Query(`SELECT u.id,u.full_name,u.phone,u.email,count(a.id) FROM users u
		LEFT JOIN accounts a ON a.user_id=u.id WHERE u.role='client' GROUP BY u.id ORDER BY u.id`)
	for rows.Next() {
		var x AdminUser
		rows.Scan(&x.ID, &x.FullName, &x.Phone, &x.Email, &x.Accounts)
		users = append(users, x)
	}
	rows.Close()
	var accs []AdminAccount
	rows2, _ := db.Query(`SELECT a.id,a.number,u.full_name,a.balance,a.status FROM accounts a
		JOIN users u ON u.id=a.user_id WHERE u.role='client' ORDER BY a.id`)
	for rows2.Next() {
		var x AdminAccount
		rows2.Scan(&x.ID, &x.Number, &x.Owner, &x.Balance, &x.Status)
		accs = append(accs, x)
	}
	rows2.Close()
	render(w, "admin.html", Page{User: u, Data: map[string]any{"Users": users, "Accounts": accs}})
}

func adminToggle(w http.ResponseWriter, r *http.Request) {
	u := requireUser(w, r)
	if u == nil || u.Role != "admin" || r.Method != http.MethodPost {
		http.Error(w, "Доступ запрещён", http.StatusForbidden)
		return
	}
	id, _ := strconv.ParseInt(r.FormValue("id"), 10, 64)
	db.Exec(`UPDATE accounts SET status = CASE WHEN status='active' THEN 'blocked' ELSE 'active' END WHERE id=$1`, id)
	http.Redirect(w, r, "/admin", http.StatusSeeOther)
}
