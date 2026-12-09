-- Synthetic data for browsing sqliteye. Run against a new database file.
PRAGMA foreign_keys = ON;

BEGIN;

CREATE TABLE users (
    id INTEGER PRIMARY KEY,
    name TEXT NOT NULL,
    email TEXT UNIQUE,
    role TEXT NOT NULL DEFAULT 'member',
    country TEXT,
    website TEXT,
    note TEXT,
    created_at TEXT NOT NULL
);

INSERT INTO users VALUES
    (1, '홍길동', 'hong@example.com', 'admin', '대한민국', 'https://example.com/hong', '한글 표시와 긴 텍스트를 확인하기 위한 사용자입니다. 좌우로 열을 이동해 보세요.', '2026-12-01 09:00:00'),
    (2, '김선달', 'kim@example.com', 'member', '대한민국', NULL, '첫 번째 줄' || char(10) || '두 번째 줄', '2026-12-02 10:30:00'),
    (3, 'Alice', 'alice@example.com', 'member', 'USA', 'https://example.com/alice', 'Move left or right to browse the columns.', '2026-12-03 12:00:00'),
    (4, 'Bob', NULL, 'guest', 'UK', NULL, NULL, '2026-12-04 15:45:00'),
    (5, '王小明', 'xiaoming@example.com', 'member', '中国', NULL, 'SQLite 🔍', '2026-12-05 08:20:00');

CREATE TABLE products (
    id INTEGER PRIMARY KEY,
    name TEXT NOT NULL,
    price INTEGER NOT NULL CHECK (price >= 0),
    stock INTEGER NOT NULL CHECK (stock >= 0),
    description TEXT
);

INSERT INTO products VALUES
    (1, 'Mechanical keyboard', 129000, 12, 'Keyboard navigation test'),
    (2, 'Wireless mouse', 49000, 30, NULL),
    (3, 'USB-C cable', 15000, 0, ''),
    (4, 'Laptop stand', 39000, 8, 'Lightweight aluminum stand');

CREATE TABLE orders (
    id INTEGER PRIMARY KEY,
    user_id INTEGER NOT NULL REFERENCES users(id),
    product_id INTEGER NOT NULL REFERENCES products(id),
    quantity INTEGER NOT NULL CHECK (quantity > 0),
    status TEXT NOT NULL CHECK (status IN ('pending', 'paid', 'cancelled')),
    ordered_at TEXT NOT NULL
);

INSERT INTO orders VALUES
    (1, 1, 1, 1, 'paid', '2026-12-06 10:00:00'),
    (2, 2, 2, 2, 'paid', '2026-12-06 11:30:00'),
    (3, 3, 3, 3, 'pending', '2026-12-07 09:15:00'),
    (4, 1, 4, 1, 'cancelled', '2026-12-07 14:00:00'),
    (5, 5, 2, 1, 'paid', '2026-12-08 16:20:00');

CREATE INDEX orders_user_id_idx ON orders(user_id);

CREATE TABLE attachments (
    id INTEGER PRIMARY KEY,
    filename TEXT NOT NULL,
    content BLOB
);

INSERT INTO attachments VALUES
    (1, 'sample.bin', x'000102030405060708090A0B0C0D0E0F'),
    (2, 'empty.bin', x''),
    (3, 'missing.bin', NULL);

CREATE TABLE event_logs (
    id INTEGER PRIMARY KEY,
    user_id INTEGER NOT NULL REFERENCES users(id),
    level TEXT NOT NULL,
    message TEXT NOT NULL,
    duration_ms REAL,
    created_at TEXT NOT NULL
);

-- More than 100 rows to exercise the preview limit and row scrolling.
WITH RECURSIVE numbers(n) AS (
    VALUES (1)
    UNION ALL SELECT n + 1 FROM numbers WHERE n < 250
)
INSERT INTO event_logs
SELECT n,
       (n - 1) % 5 + 1,
       CASE WHEN n % 15 = 0 THEN 'ERROR' WHEN n % 5 = 0 THEN 'WARN' ELSE 'INFO' END,
       printf('Test event #%03d', n),
       CASE WHEN n % 10 = 0 THEN NULL ELSE n * 1.25 END,
       datetime('2026-12-01 00:00:00', printf('+%d minutes', n))
FROM numbers;

CREATE TABLE empty_table (
    id INTEGER PRIMARY KEY,
    note TEXT
);

CREATE VIEW order_summary AS
SELECT o.id AS order_id,
       u.name AS customer,
       p.name AS product,
       o.quantity,
       p.price * o.quantity AS total_price,
       o.status,
       o.ordered_at
FROM orders AS o
JOIN users AS u ON u.id = o.user_id
JOIN products AS p ON p.id = o.product_id;

COMMIT;
