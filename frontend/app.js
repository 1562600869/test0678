let currentCustomerId = null;
let currentCustomerName = null;

document.addEventListener('DOMContentLoaded', function() {
    initTabs();
    loadKeys();
    loadCustomers();
});

function initTabs() {
    const tabBtns = document.querySelectorAll('.tab-btn');
    tabBtns.forEach(btn => {
        btn.addEventListener('click', function() {
            const tabId = this.getAttribute('data-tab');
            switchTab(tabId);
        });
    });
}

function switchTab(tabId) {
    document.querySelectorAll('.tab-btn').forEach(btn => {
        btn.classList.remove('active');
    });
    document.querySelectorAll('.tab-content').forEach(content => {
        content.classList.remove('active');
    });
    document.querySelector(`.tab-btn[data-tab="${tabId}"]`).classList.add('active');
    document.getElementById(tabId).classList.add('active');
}

async function loadKeys() {
    try {
        const response = await fetch('/api/keys');
        const keys = await response.json();
        renderKeys(keys);
    } catch (error) {
        showToast('加载密钥失败: ' + error.message, 'error');
    }
}

function renderKeys(keys) {
    const tbody = document.getElementById('keys-body');
    if (keys.length === 0) {
        tbody.innerHTML = '<tr><td colspan="7" class="empty">暂无数据</td></tr>';
        return;
    }

    tbody.innerHTML = keys.map(key => {
        const planNames = { 'free': '免费版', 'basic': '基础版', 'pro': '专业版' };
        const usagePercent = (key.today_calls / key.daily_limit * 100).toFixed(1);
        const successRate = key.success_rate.toFixed(2);
        
        let statusClass = 'status-normal';
        let statusText = '正常';
        if (key.is_over_limit) {
            statusClass = 'status-over-limit';
            statusText = '已超限';
        } else if (key.today_calls > key.daily_limit * 0.8) {
            statusClass = 'status-warning';
            statusText = '接近限额';
        }

        const rowClass = key.is_over_limit ? 'row-over-limit' : '';

        return `
            <tr class="${rowClass}">
                <td>${escapeHtml(key.customer_name)}</td>
                <td><span class="badge badge-${key.plan_type}">${planNames[key.plan_type]}</span></td>
                <td><code class="key-text">${key.key}</code></td>
                <td>
                    <div class="usage-bar">
                        <div class="usage-fill ${key.is_over_limit ? 'fill-danger' : (key.today_calls > key.daily_limit * 0.8 ? 'fill-warning' : 'fill-success')}" style="width: ${Math.min(usagePercent, 100)}%"></div>
                        <span class="usage-text">${key.today_calls} / ${key.daily_limit}</span>
                    </div>
                </td>
                <td>${key.total_calls}</td>
                <td>${successRate}%</td>
                <td><span class="status ${statusClass}">${statusText}</span></td>
            </tr>
        `;
    }).join('');
}

async function loadCustomers() {
    try {
        const response = await fetch('/api/customers');
        const customers = await response.json();
        renderCustomers(customers);
    } catch (error) {
        showToast('加载客户失败: ' + error.message, 'error');
    }
}

function renderCustomers(customers) {
    const tbody = document.getElementById('customers-body');
    if (customers.length === 0) {
        tbody.innerHTML = '<tr><td colspan="7" class="empty">暂无数据</td></tr>';
        return;
    }

    const planNames = { 'free': '免费版', 'basic': '基础版', 'pro': '专业版' };
    const planBadges = { 'free': 'badge-free', 'basic': 'badge-basic', 'pro': 'badge-pro' };

    tbody.innerHTML = customers.map(customer => `
        <tr>
            <td>${customer.id}</td>
            <td>${escapeHtml(customer.company_name)}</td>
            <td>${escapeHtml(customer.contact_email)}</td>
            <td><span class="badge ${planBadges[customer.plan_type]}">${planNames[customer.plan_type]}</span></td>
            <td>${customer.daily_limit} 次/天</td>
            <td>${formatDate(customer.created_at)}</td>
            <td>
                <button class="btn-action" onclick="openKeysModal(${customer.id}, '${escapeHtml(customer.company_name)}')">管理密钥</button>
            </td>
        </tr>
    `).join('');
}

function openCustomerModal() {
    document.getElementById('customer-modal').style.display = 'block';
}

function closeCustomerModal() {
    document.getElementById('customer-modal').style.display = 'none';
    document.getElementById('customer-form').reset();
}

async function createCustomer(event) {
    event.preventDefault();
    
    const formData = {
        company_name: document.getElementById('company_name').value,
        contact_email: document.getElementById('contact_email').value,
        plan_type: document.getElementById('plan_type').value
    };

    try {
        const response = await fetch('/api/customers', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify(formData)
        });

        if (response.ok) {
            showToast('客户创建成功', 'success');
            closeCustomerModal();
            loadCustomers();
        } else {
            const error = await response.text();
            showToast('创建失败: ' + error, 'error');
        }
    } catch (error) {
        showToast('创建失败: ' + error.message, 'error');
    }
}

function openKeysModal(customerId, customerName) {
    currentCustomerId = customerId;
    currentCustomerName = customerName;
    document.getElementById('keys-modal-title').textContent = `${customerName} - API密钥`;
    document.getElementById('keys-modal').style.display = 'block';
    loadCustomerKeys();
}

function closeKeysModal() {
    document.getElementById('keys-modal').style.display = 'none';
    currentCustomerId = null;
    currentCustomerName = null;
}

async function loadCustomerKeys() {
    if (!currentCustomerId) return;

    try {
        const response = await fetch(`/api/customers/${currentCustomerId}/keys`);
        const keys = await response.json();
        renderCustomerKeys(keys);
    } catch (error) {
        showToast('加载密钥失败: ' + error.message, 'error');
    }
}

function renderCustomerKeys(keys) {
    const tbody = document.getElementById('customer-keys-body');
    if (keys.length === 0) {
        tbody.innerHTML = '<tr><td colspan="4" class="empty">暂无密钥，点击上方按钮生成</td></tr>';
        return;
    }

    tbody.innerHTML = keys.map(key => `
        <tr>
            <td><code class="key-text">${key.key}</code></td>
            <td>${formatDate(key.created_at)}</td>
            <td><span class="status ${key.is_active ? 'status-normal' : 'status-disabled'}">${key.is_active ? '启用' : '禁用'}</span></td>
            <td>
                <button class="btn-action" onclick="copyToClipboard('${key.key}')">复制</button>
            </td>
        </tr>
    `).join('');
}

async function generateNewKey() {
    if (!currentCustomerId) return;

    try {
        const response = await fetch(`/api/customers/${currentCustomerId}`, {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' }
        });

        if (response.ok) {
            const key = await response.json();
            showToast('密钥生成成功: ' + key.key, 'success');
            loadCustomerKeys();
            loadKeys();
        } else {
            const error = await response.text();
            showToast('生成失败: ' + error, 'error');
        }
    } catch (error) {
        showToast('生成失败: ' + error.message, 'error');
    }
}

function copyToClipboard(text) {
    navigator.clipboard.writeText(text).then(() => {
        showToast('已复制到剪贴板', 'success');
    }).catch(() => {
        showToast('复制失败', 'error');
    });
}

function formatDate(dateStr) {
    const date = new Date(dateStr);
    return date.toLocaleString('zh-CN', {
        year: 'numeric',
        month: '2-digit',
        day: '2-digit',
        hour: '2-digit',
        minute: '2-digit'
    });
}

function escapeHtml(text) {
    const div = document.createElement('div');
    div.textContent = text;
    return div.innerHTML;
}

function showToast(message, type = 'info') {
    const toast = document.getElementById('toast');
    toast.textContent = message;
    toast.className = `toast toast-${type}`;
    toast.style.display = 'block';
    
    setTimeout(() => {
        toast.style.display = 'none';
    }, 3000);
}

window.onclick = function(event) {
    const customerModal = document.getElementById('customer-modal');
    const keysModal = document.getElementById('keys-modal');
    if (event.target === customerModal) {
        closeCustomerModal();
    }
    if (event.target === keysModal) {
        closeKeysModal();
    }
}
