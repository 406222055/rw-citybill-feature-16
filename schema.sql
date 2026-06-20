CREATE TABLE logistics_orders (
  id VARCHAR(32) PRIMARY KEY,
  order_no VARCHAR(32) NOT NULL UNIQUE,
  customer_name VARCHAR(100) NOT NULL,
  origin VARCHAR(160) NOT NULL,
  destination VARCHAR(160) NOT NULL,
  vehicle_type VARCHAR(20) NOT NULL,
  distance_km DECIMAL(10,2) NOT NULL,
  weight_kg DECIMAL(10,2) NOT NULL,
  urgent BOOLEAN NOT NULL DEFAULT FALSE,
  base_fee INT NOT NULL,
  distance_fee INT NOT NULL,
  weight_fee INT NOT NULL,
  urgent_fee INT NOT NULL,
  total_fee INT NOT NULL,
  status VARCHAR(20) NOT NULL,
  settlement_id VARCHAR(32),
  remark VARCHAR(500),
  settlement_remark VARCHAR(500),
  payment_method VARCHAR(40),
  pricing_rule_id VARCHAR(32),
  pricing_rule_version INT,
  pricing_breakdown JSON,
  created_at TIMESTAMP NOT NULL,
  settled_at TIMESTAMP NULL,
  paid_at TIMESTAMP NULL,
  cancelled_at TIMESTAMP NULL,
  CONSTRAINT chk_logistics_orders_status CHECK (status IN ('draft', 'settled', 'paid', 'cancelled'))
);

CREATE INDEX idx_logistics_orders_status ON logistics_orders(status);
CREATE INDEX idx_logistics_orders_customer ON logistics_orders(customer_name);
CREATE INDEX idx_logistics_orders_created_at ON logistics_orders(created_at);
CREATE INDEX idx_logistics_orders_pricing_rule ON logistics_orders(pricing_rule_id);

CREATE TABLE settlements (
  id VARCHAR(32) PRIMARY KEY,
  settlement_no VARCHAR(32) NOT NULL UNIQUE,
  order_id VARCHAR(32) NOT NULL,
  order_no VARCHAR(32) NOT NULL,
  customer_name VARCHAR(100) NOT NULL,
  receivable_fee INT NOT NULL,
  status VARCHAR(20) NOT NULL,
  payment_method VARCHAR(40),
  remark VARCHAR(500),
  created_at TIMESTAMP NOT NULL,
  paid_at TIMESTAMP NULL,
  CONSTRAINT fk_settlements_order FOREIGN KEY (order_id) REFERENCES logistics_orders(id),
  CONSTRAINT chk_settlements_status CHECK (status IN ('unpaid', 'paid'))
);

CREATE INDEX idx_settlements_order_id ON settlements(order_id);
CREATE INDEX idx_settlements_status ON settlements(status);

CREATE TABLE audit_logs (
  id VARCHAR(32) PRIMARY KEY,
  order_id VARCHAR(32) NOT NULL,
  action VARCHAR(40) NOT NULL,
  message VARCHAR(500) NOT NULL,
  created_at TIMESTAMP NOT NULL,
  CONSTRAINT fk_audit_logs_order FOREIGN KEY (order_id) REFERENCES logistics_orders(id)
);

CREATE INDEX idx_audit_logs_order_id ON audit_logs(order_id);
CREATE INDEX idx_audit_logs_created_at ON audit_logs(created_at);

CREATE TABLE global_pricing_config (
  id INT PRIMARY KEY DEFAULT 1,
  distance_unit_price INT NOT NULL,
  weight_unit_price INT NOT NULL,
  weight_free_threshold INT NOT NULL,
  urgent_rate DECIMAL(5,4) NOT NULL,
  updated_at TIMESTAMP NOT NULL,
  CONSTRAINT chk_global_pricing_config_id CHECK (id = 1)
);

CREATE TABLE vehicle_base_fees (
  id VARCHAR(32) PRIMARY KEY,
  pricing_rule_id VARCHAR(32),
  vehicle_type VARCHAR(20) NOT NULL,
  base_fee INT NOT NULL,
  created_at TIMESTAMP NOT NULL,
  CONSTRAINT chk_vehicle_base_fees_type CHECK (vehicle_type IN ('bike', 'van', 'truck'))
);

CREATE INDEX idx_vehicle_base_fees_rule ON vehicle_base_fees(pricing_rule_id);

CREATE TABLE customer_pricing_rules (
  id VARCHAR(32) PRIMARY KEY,
  customer_name VARCHAR(100) NOT NULL,
  distance_unit_price INT,
  weight_unit_price INT,
  urgent_rate DECIMAL(5,4),
  discount_factor DECIMAL(5,4),
  effective_date TIMESTAMP NOT NULL,
  expiry_date TIMESTAMP NULL,
  version INT NOT NULL DEFAULT 1,
  is_active BOOLEAN NOT NULL DEFAULT TRUE,
  created_at TIMESTAMP NOT NULL,
  updated_at TIMESTAMP NOT NULL,
  created_by VARCHAR(50) NOT NULL,
  updated_by VARCHAR(50) NOT NULL,
  remark VARCHAR(500)
);

CREATE INDEX idx_customer_pricing_rules_customer ON customer_pricing_rules(customer_name);
CREATE INDEX idx_customer_pricing_rules_effective ON customer_pricing_rules(effective_date);
CREATE INDEX idx_customer_pricing_rules_active ON customer_pricing_rules(is_active);

CREATE TABLE pricing_rule_change_logs (
  id VARCHAR(32) PRIMARY KEY,
  rule_id VARCHAR(32) NOT NULL,
  customer_name VARCHAR(100) NOT NULL,
  action VARCHAR(20) NOT NULL,
  operator VARCHAR(50) NOT NULL,
  old_rule JSON,
  new_rule JSON,
  change_summary VARCHAR(1000) NOT NULL,
  created_at TIMESTAMP NOT NULL,
  CONSTRAINT chk_pricing_rule_change_logs_action CHECK (action IN ('create', 'update', 'delete'))
);

CREATE INDEX idx_pricing_rule_change_logs_rule ON pricing_rule_change_logs(rule_id);
CREATE INDEX idx_pricing_rule_change_logs_customer ON pricing_rule_change_logs(customer_name);
CREATE INDEX idx_pricing_rule_change_logs_created_at ON pricing_rule_change_logs(created_at);

INSERT INTO logistics_orders (
  id, order_no, customer_name, origin, destination, vehicle_type,
  distance_km, weight_kg, urgent, base_fee, distance_fee, weight_fee,
  urgent_fee, total_fee, status, remark, created_at
) VALUES
('ord_seed_001', 'ORD-20260619-001', '星河便利店', '成都高新区仓', '天府三街门店', 'van',
 18.40, 320.00, FALSE, 2800, 7728, 1760, 0, 12288, 'draft', '初始化演示订单', CURRENT_TIMESTAMP),
('ord_seed_002', 'ORD-20260619-002', '锦城生鲜', '龙泉分拨中心', '春熙路前置仓', 'truck',
 31.20, 860.00, TRUE, 4600, 13104, 6080, 4281, 28065, 'draft', '初始化演示订单', CURRENT_TIMESTAMP);
