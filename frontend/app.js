const api = {
  overview: "/api/overview",
  orders: "/api/orders",
  settlements: "/api/settlements",
  auditLogs: "/api/audit-logs",
  pricingRules: "/api/pricing-rules",
  pricingRuleChangeLogs: "/api/pricing-rule-change-logs",
  globalPricingConfig: "/api/global-pricing-config",
};

const stateText = {
  draft: "待结算",
  settled: "待收款",
  paid: "已收款",
  cancelled: "已取消",
};

const vehicleText = {
  bike: "电动车",
  van: "面包车",
  truck: "厢货",
};

const actionText = {
  create: "创建",
  update: "更新",
  delete: "删除",
};

let globalState = {
  orders: [],
  settlements: [],
  auditLogs: [],
  pricingRules: [],
  pricingRuleChangeLogs: [],
  globalPricingConfig: null,
  editingRuleId: null,
  currentOrderDetail: null,
};

const money = (cent) => `¥${(cent / 100).toFixed(2)}`;

function fmtTime(value) {
  if (!value) return "-";
  return new Date(value).toLocaleString("zh-CN", { hour12: false });
}

function fmtDate(value) {
  if (!value) return "-";
  return new Date(value).toLocaleDateString("zh-CN");
}

async function request(url, options = {}) {
  const res = await fetch(url, {
    headers: { "Content-Type": "application/json" },
    ...options,
  });
  const data = await res.json();
  if (!res.ok) {
    throw new Error(data.error || "请求失败");
  }
  return data;
}

async function loadAll() {
  const [overview, orders, settlements, logs, pricingRules, globalConfig] = await Promise.all([
    request(api.overview),
    request(api.orders),
    request(api.settlements),
    request(api.auditLogs),
    request(api.pricingRules),
    request(api.globalPricingConfig),
  ]);
  globalState.orders = orders;
  globalState.settlements = settlements;
  globalState.auditLogs = logs;
  globalState.pricingRules = pricingRules;
  globalState.globalPricingConfig = globalConfig;
  renderStats(overview);
  renderOrders(orders);
  renderSettlements(settlements);
  renderAuditLogs(logs);
  renderPricingRules(pricingRules, globalConfig);
}

function renderStats(data) {
  const items = [
    ["订单总数", data.totalOrders],
    ["待结应收", money(data.receivableFee)],
    ["已收金额", money(data.paidFee)],
    ["待收订单", data.settledOrders],
  ];
  document.querySelector("#stats").innerHTML = items
    .map(([label, value]) => `<div class="stat"><span>${label}</span><strong>${value}</strong></div>`)
    .join("");
}

function getPricingBadge(order) {
  if (order.pricingRuleId) {
    return `<span class="pricing-badge custom">专属规则 v${order.pricingRuleVersion}</span>`;
  }
  return `<span class="pricing-badge global">全局规则</span>`;
}

function renderOrders(orders) {
  document.querySelector("#orderCount").textContent = `${orders.length} 单`;
  document.querySelector("#orderRows").innerHTML = orders
    .map((order) => {
      const canSettle = order.status === "draft";
      const canPay = order.status === "settled";
      const canCancel = order.status === "draft" || order.status === "settled";
      const hasCustomRule = order.pricingRuleId;
      return `
        <tr>
          <td>
            <strong class="order-link" onclick="showOrderDetail('${order.id}')">${order.orderNo}</strong>
            <div class="route">${fmtTime(order.createdAt)}</div>
          </td>
          <td>
            ${escapeHtml(order.customerName)}
            ${getPricingBadge(order)}
            <div class="route">${vehicleText[order.vehicleType] || order.vehicleType}${order.urgent ? " / 加急" : ""}</div>
          </td>
          <td>
            ${escapeHtml(order.origin)}
            <div class="route">到 ${escapeHtml(order.destination)}，${order.distanceKm} km，${order.weightKg} kg</div>
          </td>
          <td>
            <div class="fee">${money(order.totalFee)}</div>
            <div class="route">基础 ${money(order.baseFee)} / 里程 ${money(order.distanceFee)} / 重量 ${money(order.weightFee)}</div>
          </td>
          <td><span class="tag ${order.status}">${stateText[order.status]}</span></td>
          <td>
            <div class="actions">
              <button class="ghost" onclick="showOrderDetail('${order.id}')">详情</button>
              ${canSettle ? `<button onclick="settleOrder('${order.id}')">生成结算单</button>` : ""}
              ${canPay ? `<button class="secondary" onclick="payOrder('${order.id}')">确认收款</button>` : ""}
              ${canCancel ? `<button class="warn" onclick="cancelOrder('${order.id}')">取消</button>` : ""}
            </div>
          </td>
        </tr>
      `;
    })
    .join("");
}

function renderSettlements(items) {
  document.querySelector("#settlementList").innerHTML =
    items.length === 0
      ? `<p class="message">暂无结算单</p>`
      : items
          .map(
            (item) => `
            <div class="item">
              <div class="item-head">
                <span>${item.settlementNo}</span>
                <span>${money(item.receivableFee)}</span>
              </div>
              <p>${escapeHtml(item.customerName)} / ${item.orderNo}</p>
              <p>${item.status === "paid" ? "已收款" : "待收款"}，${fmtTime(item.createdAt)}</p>
            </div>
          `,
          )
          .join("");
}

function renderAuditLogs(items) {
  document.querySelector("#auditList").innerHTML =
    items.length === 0
      ? `<p class="message">暂无记录</p>`
      : items
          .slice(0, 20)
          .map(
            (item) => `
            <div class="item">
              <div class="item-head">
                <span>${escapeHtml(item.action)}</span>
                <span>${fmtTime(item.createdAt)}</span>
              </div>
              <p>${escapeHtml(item.message)}</p>
            </div>
          `,
          )
          .join("");
}

function getRuleCoverageSummary(rule) {
  const coverage = [];
  if (rule.vehicleBaseFees && rule.vehicleBaseFees.length > 0) {
    coverage.push("基础价");
  }
  if (rule.distanceUnitPrice != null) {
    coverage.push("里程价");
  }
  if (rule.weightUnitPrice != null) {
    coverage.push("超重价");
  }
  if (rule.urgentRate != null) {
    coverage.push("加急费");
  }
  if (rule.discountFactor != null) {
    coverage.push(`全单${(rule.discountFactor * 10).toFixed(1)}折`);
  }
  return coverage.length > 0 ? coverage.join("、") : "无覆盖";
}

function renderPricingRules(rules, globalConfig) {
  const tbody = document.querySelector("#pricingRuleRows");
  if (rules.length === 0) {
    tbody.innerHTML = `<tr><td colspan="7" style="text-align:center; color: var(--muted); padding: 24px;">暂无客户专属规则，全部客户使用全局规则</td></tr>`;
  } else {
    tbody.innerHTML = rules
      .map((rule) => {
        const expiryText = rule.expiryDate ? fmtDate(rule.expiryDate) : "长期有效";
        const statusText = rule.isActive ? "生效中" : "已停用";
        const statusClass = rule.isActive ? "paid" : "cancelled";
        return `
          <tr>
            <td>
              <strong>${escapeHtml(rule.customerName)}</strong>
              ${rule.remark ? `<div class="route">${escapeHtml(rule.remark)}</div>` : ""}
            </td>
            <td>${getRuleCoverageSummary(rule)}</td>
            <td>
              <div>${fmtDate(rule.effectiveDate)}</div>
              <div class="route">至 ${expiryText}</div>
            </td>
            <td>v${rule.version}</td>
            <td><span class="tag ${statusClass}">${statusText}</span></td>
            <td>
              <div>${escapeHtml(rule.updatedBy)}</div>
              <div class="route">${fmtTime(rule.updatedAt)}</div>
            </td>
            <td>
              <div class="actions">
                <button class="ghost" onclick="editPricingRule('${rule.id}')">编辑</button>
                <button class="ghost" onclick="showChangeLog('${rule.id}')">历史</button>
                <button class="warn" onclick="deletePricingRule('${rule.id}')">删除</button>
              </div>
            </td>
          </tr>
        `;
      })
      .join("");
  }

  if (globalConfig) {
    const baseFeesText = globalConfig.vehicleBaseFees
      .map((bf) => `${vehicleText[bf.vehicleType]} ${money(bf.baseFee)}`)
      .join("、");
    document.querySelector("#globalPricingInfo").innerHTML = `
      <strong>全局基础规则：</strong>
      ${baseFeesText}
      | 里程单价 ${money(globalConfig.distanceUnitPrice)}/公里
      | 超重单价 ${money(globalConfig.weightUnitPrice)}/kg（超${globalConfig.weightFreeThreshold}kg）
      | 加急费率 ${(globalConfig.urgentRate * 100).toFixed(1)}%
    `;
  }
}

async function showOrderDetail(orderId) {
  let detail;
  try {
    detail = await request(`${api.orders}/${orderId}`);
  } catch (e) {
    alert("加载订单详情失败：" + e.message);
    return;
  }
  const order = detail.order;
  globalState.currentOrderDetail = order;

  let breakdownHtml = "";
  if (order.pricingBreakdown && order.pricingBreakdown.length > 0) {
    breakdownHtml = order.pricingBreakdown
      .map((item) => {
        const customClass = item.useCustomRule ? "custom" : "";
        const badge = item.useCustomRule ? `<span class="custom-tag">专属</span>` : "";
        const desc = item.ruleDescription ? `<div class="route">${escapeHtml(item.ruleDescription)}</div>` : "";
        return `
          <div class="breakdown-item">
            <div>
              ${escapeHtml(item.name)}${badge}
              ${desc}
            </div>
            <div class="${customClass}">${money(item.amount)}</div>
          </div>
        `;
      })
      .join("");
  }

  let ruleInfoHtml = "";
  const appliedRule = detail.appliedPricingRule;
  const latestRule = detail.latestPricingRule;
  const statusBadgeClass =
    detail.pricingRuleStatus === "current"
      ? "pricing-badge custom"
      : detail.pricingRuleStatus === "updated"
      ? "pricing-badge custom"
      : detail.pricingRuleStatus === "deleted"
      ? "pricing-badge custom"
      : "pricing-badge global";
  const statusNoteClass =
    detail.pricingRuleStatus === "current"
      ? ""
      : detail.pricingRuleStatus === "updated"
      ? "color: var(--amber)"
      : detail.pricingRuleStatus === "deleted"
      ? "color: var(--danger)"
      : "";

  if (detail.pricingRuleStatus !== "global" && appliedRule) {
    let versionNote = "";
    const isApprox = detail.ruleVersionExact === false;
    if (detail.pricingRuleStatus === "updated") {
      versionNote = `<div class="row"><span class="label">说明：</span><span style="${statusNoteClass}">此为订单创建时使用的 v${order.pricingRuleVersion} 版本规则，当前最新版本为 v${latestRule.version}</span></div>`;
    } else if (detail.pricingRuleStatus === "deleted") {
      versionNote = `<div class="row"><span class="label">说明：</span><span style="${statusNoteClass}">此为订单创建时使用的 v${order.pricingRuleVersion} 版本规则，该规则已被删除</span></div>`;
    }
    if (isApprox) {
      versionNote += `<div class="row"><span class="label">提示：</span><span style="color: var(--amber);">精确版本记录缺失，以下内容为同期最接近版本的参考信息</span></div>`;
    }

    ruleInfoHtml = `
      <div class="order-detail-section">
        <h4>使用的计费规则</h4>
        <div class="rule-detail">
          <div class="row">
          <span class="label">规则类型：</span>
          <span class="${statusBadgeClass}" style="margin-right: 8px;">${escapeHtml(detail.pricingRuleStatusText)}</span>
        </div>
          ${versionNote}
          <div class="row"><span class="label">版本：</span><span>v${order.pricingRuleVersion}</span></div>
          <div class="row"><span class="label">覆盖项：</span><span>${getRuleCoverageSummary(appliedRule)}</span></div>
          <div class="row"><span class="label">生效日期：</span><span>${fmtDate(appliedRule.effectiveDate)} ~ ${appliedRule.expiryDate ? fmtDate(appliedRule.expiryDate) : "长期有效"}</span></div>
          ${
            appliedRule.remark
              ? `<div class="row"><span class="label">备注：</span><span>${escapeHtml(appliedRule.remark)}</span></div>`
              : ""
          }
        </div>
      </div>
    `;
  } else if (detail.pricingRuleStatus !== "global") {
    ruleInfoHtml = `
      <div class="order-detail-section">
        <h4>使用的计费规则</h4>
        <div class="rule-detail">
          <div class="row"><span class="label">规则类型：</span><span>客户专属规则 v${order.pricingRuleVersion}</span></div>
          <div class="row"><span class="label">说明：</span><span style="color: var(--amber);">该规则版本快照无法恢复，仅保留版本号记录</span></div>
        </div>
      </div>
    `;
  } else {
    ruleInfoHtml = `
      <div class="order-detail-section">
        <h4>使用的计费规则</h4>
        <div class="rule-detail">
          <div class="row"><span class="label">规则类型：</span><span>全局基础规则</span></div>
        </div>
      </div>
    `;
  }

  document.querySelector("#orderDetailContent").innerHTML = `
    <div class="order-detail-section">
      <h4>订单信息</h4>
      <div class="order-detail-grid">
        <div><span class="label">订单号：</span>${order.orderNo}</div>
        <div><span class="label">状态：</span><span class="tag ${order.status}">${stateText[order.status]}</span></div>
        <div><span class="label">客户：</span>${escapeHtml(order.customerName)}</div>
        <div><span class="label">创建时间：</span>${fmtTime(order.createdAt)}</div>
        <div><span class="label">起点：</span>${escapeHtml(order.origin)}</div>
        <div><span class="label">终点：</span>${escapeHtml(order.destination)}</div>
        <div><span class="label">车型：</span>${vehicleText[order.vehicleType] || order.vehicleType}</div>
        <div><span class="label">是否加急：</span>${order.urgent ? "是" : "否"}</div>
        <div><span class="label">里程：</span>${order.distanceKm} km</div>
        <div><span class="label">重量：</span>${order.weightKg} kg</div>
        ${order.remark ? `<div style="grid-column: span 2;"><span class="label">备注：</span>${escapeHtml(order.remark)}</div>` : ""}
      </div>
    </div>

    <div class="order-detail-section">
      <h4>计费明细 ${getPricingBadge(order)}</h4>
      ${breakdownHtml}
      <div class="breakdown-item" style="font-weight: 700; font-size: 16px; border-top: 2px solid var(--line); margin-top: 4px; padding-top: 12px;">
        <div>合计</div>
        <div>${money(order.totalFee)}</div>
      </div>
    </div>

    ${ruleInfoHtml}
  `;

  document.querySelector("#orderDetailModal").classList.remove("hidden");
}

function closeOrderDetailModal() {
  document.querySelector("#orderDetailModal").classList.add("hidden");
  globalState.currentOrderDetail = null;
}

function openPricingRuleModal() {
  globalState.editingRuleId = null;
  document.querySelector("#modalTitle").textContent = "新增客户专属规则";
  document.querySelector("#pricingRuleForm").reset();
  const today = new Date().toISOString().split("T")[0];
  document.querySelector('input[name="effectiveDate"]').value = today;
  document.querySelector('input[name="customerName"]').disabled = false;
  document.querySelector("#pricingRuleModal").classList.remove("hidden");
}

function editPricingRule(ruleId) {
  const rule = globalState.pricingRules.find((r) => r.id === ruleId);
  if (!rule) return;
  globalState.editingRuleId = ruleId;
  document.querySelector("#modalTitle").textContent = "编辑客户专属规则";
  const form = document.querySelector("#pricingRuleForm");
  form.reset();
  form.customerName.value = rule.customerName;
  form.customerName.disabled = true;
  form.effectiveDate.value = rule.effectiveDate.split("T")[0];
  if (rule.expiryDate) {
    form.expiryDate.value = rule.expiryDate.split("T")[0];
  }
  form.operator.value = "admin";
  form.remark.value = rule.remark || "";
  form.isActive.checked = rule.isActive;

  if (rule.vehicleBaseFees) {
    rule.vehicleBaseFees.forEach((bf) => {
      if (bf.vehicleType === "bike") form.bikeBaseFee.value = bf.baseFee;
      if (bf.vehicleType === "van") form.vanBaseFee.value = bf.baseFee;
      if (bf.vehicleType === "truck") form.truckBaseFee.value = bf.baseFee;
    });
  }
  if (rule.distanceUnitPrice != null) form.distanceUnitPrice.value = rule.distanceUnitPrice;
  if (rule.weightUnitPrice != null) form.weightUnitPrice.value = rule.weightUnitPrice;
  if (rule.urgentRate != null) form.urgentRate.value = (rule.urgentRate * 100).toFixed(1);
  if (rule.discountFactor != null) form.discountFactor.value = (rule.discountFactor * 10).toFixed(1);

  document.querySelector("#pricingRuleModal").classList.remove("hidden");
}

function closePricingRuleModal() {
  document.querySelector("#pricingRuleModal").classList.add("hidden");
  globalState.editingRuleId = null;
}

async function submitPricingRule(e) {
  e.preventDefault();
  const form = e.currentTarget;
  const formData = new FormData(form);

  const vehicleBaseFees = [];
  const bikeFee = formData.get("bikeBaseFee");
  const vanFee = formData.get("vanBaseFee");
  const truckFee = formData.get("truckBaseFee");
  if (bikeFee) vehicleBaseFees.push({ vehicleType: "bike", baseFee: Number(bikeFee) });
  if (vanFee) vehicleBaseFees.push({ vehicleType: "van", baseFee: Number(vanFee) });
  if (truckFee) vehicleBaseFees.push({ vehicleType: "truck", baseFee: Number(truckFee) });

  const distanceUnitPrice = formData.get("distanceUnitPrice");
  const weightUnitPrice = formData.get("weightUnitPrice");
  const urgentRate = formData.get("urgentRate");
  const discountFactor = formData.get("discountFactor");
  const expiryDate = formData.get("expiryDate");

  const payload = {
    customerName: formData.get("customerName"),
    vehicleBaseFees: vehicleBaseFees.length > 0 ? vehicleBaseFees : undefined,
    distanceUnitPrice: distanceUnitPrice ? Number(distanceUnitPrice) : undefined,
    weightUnitPrice: weightUnitPrice ? Number(weightUnitPrice) : undefined,
    urgentRate: urgentRate ? Number(urgentRate) / 100 : undefined,
    discountFactor: discountFactor ? Number(discountFactor) / 10 : undefined,
    effectiveDate: formData.get("effectiveDate"),
    expiryDate: expiryDate ? expiryDate : undefined,
    operator: formData.get("operator"),
    remark: formData.get("remark") || undefined,
  };

  if (globalState.editingRuleId) {
    delete payload.customerName;
    payload.isActive = form.isActive.checked;
    if (expiryDate === "") payload.expiryDate = "";
  }

  try {
    if (globalState.editingRuleId) {
      await request(`${api.pricingRules}/${globalState.editingRuleId}`, {
        method: "PUT",
        body: JSON.stringify(payload),
      });
    } else {
      await request(api.pricingRules, {
        method: "POST",
        body: JSON.stringify(payload),
      });
    }
    closePricingRuleModal();
    await loadAll();
  } catch (err) {
    alert(err.message);
  }
}

async function deletePricingRule(ruleId) {
  const rule = globalState.pricingRules.find((r) => r.id === ruleId);
  if (!rule) return;
  if (!confirm(`确认删除客户"${rule.customerName}"的专属计费规则？`)) return;
  try {
    await request(`${api.pricingRules}/${ruleId}?operator=admin`, {
      method: "DELETE",
    });
    await loadAll();
  } catch (err) {
    alert(err.message);
  }
}

async function showChangeLog(ruleId) {
  const rule = globalState.pricingRules.find((r) => r.id === ruleId);
  if (!rule) return;
  try {
    const logs = await request(`${api.pricingRuleChangeLogs}?ruleId=${ruleId}`);
    globalState.pricingRuleChangeLogs = logs;
    renderChangeLog(logs, rule);
    document.querySelector("#changeLogModal").classList.remove("hidden");
  } catch (err) {
    alert(err.message);
  }
}

function formatRuleForDisplay(rule) {
  if (!rule) return "-";
  const parts = [];
  if (rule.vehicleBaseFees && rule.vehicleBaseFees.length > 0) {
    parts.push(
      `基础价: ${rule.vehicleBaseFees.map((bf) => `${vehicleText[bf.vehicleType]}=${money(bf.baseFee)}`).join(", ")}`,
    );
  }
  if (rule.distanceUnitPrice != null) parts.push(`里程: ${money(rule.distanceUnitPrice)}/km`);
  if (rule.weightUnitPrice != null) parts.push(`超重: ${money(rule.weightUnitPrice)}/kg`);
  if (rule.urgentRate != null) parts.push(`加急: ${(rule.urgentRate * 100).toFixed(1)}%`);
  if (rule.discountFactor != null) parts.push(`折扣: ${(rule.discountFactor * 10).toFixed(1)}折`);
  parts.push(`生效: ${fmtDate(rule.effectiveDate)}${rule.expiryDate ? " ~ " + fmtDate(rule.expiryDate) : ""}`);
  parts.push(`状态: ${rule.isActive ? "启用" : "停用"}`);
  return parts.join(" | ");
}

function renderChangeLog(logs, rule) {
  const content = document.querySelector("#changeLogContent");
  if (logs.length === 0) {
    content.innerHTML = `<p class="message">暂无变更记录</p>`;
    return;
  }

  content.innerHTML = `
    <div class="rule-detail" style="margin-bottom: 16px;">
      <div class="row"><span class="label">客户：</span><span>${escapeHtml(rule.customerName)}</span></div>
      <div class="row"><span class="label">当前版本：</span><span>v${rule.version}</span></div>
    </div>
    ${logs
      .map(
        (log) => `
      <div class="change-log-item">
        <div class="head">
          <span>${actionText[log.action]} v${log.newRule ? log.newRule.version : log.oldRule.version}</span>
          <span>${fmtTime(log.createdAt)} · ${escapeHtml(log.operator)}</span>
        </div>
        <div class="summary">${escapeHtml(log.changeSummary)}</div>
        ${log.oldRule || log.newRule ? `
          <div class="diff">
            ${log.oldRule ? `<div class="old"><strong>修改前：</strong><br>${escapeHtml(formatRuleForDisplay(log.oldRule))}</div>` : ""}
            ${log.newRule ? `<div class="new"><strong>修改后：</strong><br>${escapeHtml(formatRuleForDisplay(log.newRule))}</div>` : ""}
          </div>
        ` : ""}
      </div>
    `,
      )
      .join("")}
  `;
}

function closeChangeLogModal() {
  document.querySelector("#changeLogModal").classList.add("hidden");
}

async function settleOrder(id) {
  await runAction(() =>
    request(`/api/orders/${id}/settle`, {
      method: "POST",
      body: JSON.stringify({ remark: "前端确认生成结算单" }),
    }),
  );
}

async function payOrder(id) {
  const paymentMethod = window.prompt("请输入收款方式", "bank");
  if (!paymentMethod) return;
  await runAction(() =>
    request(`/api/orders/${id}/pay`, {
      method: "POST",
      body: JSON.stringify({ paymentMethod }),
    }),
  );
}

async function cancelOrder(id) {
  if (!window.confirm("确认取消该订单？")) return;
  await runAction(() => request(`/api/orders/${id}/cancel`, { method: "POST" }));
}

async function runAction(action) {
  try {
    await action();
    await loadAll();
  } catch (err) {
    alert(err.message);
  }
}

function escapeHtml(value) {
  return String(value ?? "")
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;")
    .replaceAll("'", "&#039;");
}

document.querySelector("#refreshBtn").addEventListener("click", loadAll);
document.querySelector("#addPricingRuleBtn").addEventListener("click", openPricingRuleModal);
document.querySelector("#pricingRuleForm").addEventListener("submit", submitPricingRule);

document.querySelector("#orderForm").addEventListener("submit", async (event) => {
  event.preventDefault();
  const form = event.currentTarget;
  const formData = new FormData(form);
  const payload = {
    customerName: formData.get("customerName"),
    origin: formData.get("origin"),
    destination: formData.get("destination"),
    vehicleType: formData.get("vehicleType"),
    distanceKm: Number(formData.get("distanceKm")),
    weightKg: Number(formData.get("weightKg")),
    urgent: formData.get("urgent") === "on",
    remark: formData.get("remark"),
  };
  const msg = document.querySelector("#formMsg");
  try {
    const result = await request(api.orders, { method: "POST", body: JSON.stringify(payload) });
    form.reset();
    form.vehicleType.value = "van";
    form.distanceKm.value = "12";
    form.weightKg.value = "180";
    let successMsg = "订单已创建，费用已计算。";
    if (result.pricingRuleId) {
      successMsg += `（使用客户专属规则 v${result.pricingRuleVersion}）`;
    }
    msg.textContent = successMsg;
    await loadAll();
  } catch (err) {
    msg.textContent = err.message;
  }
});

loadAll().catch((err) => {
  document.querySelector("#formMsg").textContent = err.message;
});
