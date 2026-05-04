const seqBtn = document.getElementById('seqBtn');
const distBtn = document.getElementById('distBtn');
const distributeBtn = document.getElementById('distributeBtn');
const resultsCard = document.getElementById('resultsCard');
const resultsList = document.getElementById('resultsList');

let lastSeqTime = 0;
let lastDistTime = 0;

// Poll for status
async function updateStatus() {
    try {
        const resp = await fetch('/api/status');
        const data = await resp.json();
        
        const statusText = document.getElementById('clusterStatusText');
        const pulse = document.getElementById('statusPulse');
        
        if (data.worker_count > 0) {
            document.getElementById('totalRecords').textContent = data.total_records.toLocaleString();
            statusText.textContent = `${data.worker_count} Workers Online ${data.is_sharded ? '(Data Sync OK)' : '(Waiting for Sync)'}`;
            pulse.style.backgroundColor = data.is_sharded ? '#10b981' : '#f59e0b';
            distributeBtn.disabled = false;
        } else {
            statusText.textContent = 'Waiting for workers...';
            pulse.style.backgroundColor = '#ef4444';
            distributeBtn.disabled = true;
        }
    } catch (e) {
        console.error('Status poll failed');
    }
}

setInterval(updateStatus, 2000);

const seqBenchBtn = document.getElementById('runSeqBench');
const parBenchBtn = document.getElementById('runParBench');

seqBenchBtn.onclick = async () => {
    seqBenchBtn.textContent = 'Running...';
    seqBenchBtn.disabled = true;
    try {
        const resp = await fetch('/api/benchmark/seq');
        const data = await resp.json();
        document.getElementById('seqETL').textContent = `${data.time_ms} ms`;
    } finally {
        seqBenchBtn.textContent = '1. Run Sequential (Baseline)';
        seqBenchBtn.disabled = false;
    }
};

parBenchBtn.onclick = async () => {
    parBenchBtn.textContent = 'Running...';
    parBenchBtn.disabled = true;
    try {
        const resp = await fetch('/api/benchmark/par');
        const data = await resp.json();
        document.getElementById('parETL').textContent = `${data.time_ms} ms`;
    } finally {
        parBenchBtn.textContent = '2. Run Local Parallel';
        parBenchBtn.disabled = false;
    }
};

distributeBtn.onclick = async () => {
    distributeBtn.textContent = 'Streaming & Preprocessing...';
    const start = performance.now();
    await fetch('/api/distribute');
    const end = performance.now();
    const time = (end - start).toFixed(0);
    document.getElementById('distETL').textContent = `${time} ms`;
    distributeBtn.textContent = 'Data Distributed (Ready for Search)';
    document.getElementById('searchSection').style.opacity = '1';
    document.getElementById('searchSection').style.pointerEvents = 'auto';
    updateStatus();
};

async function runSearch(mode) {
    const target = {
        promedio_secundaria: parseFloat(document.getElementById('gpa').value),
        ingreso_familiar: parseFloat(document.getElementById('income').value),
        region: document.getElementById('region').value,
        tipo_colegio: document.getElementById('school').value,
        clasificacion_sisfoh: document.getElementById('sisfoh').value
    };
    const k = parseInt(document.getElementById('kRange').value);

    const btn = mode === 'sequential' ? seqBtn : distBtn;
    const oldText = btn.textContent;
    btn.textContent = 'Running...';
    btn.disabled = true;

    try {
        const resp = await fetch('/api/search', {
            method: 'POST',
            body: JSON.stringify({ target, k, mode })
        });

        if (!resp.ok) {
            alert(await resp.text());
            return;
        }

        const data = await resp.json();
        
        if (mode === 'sequential') {
            lastSeqTime = data.time_ms;
            document.getElementById('seqTime').textContent = `${data.time_ms}ms`;
        } else {
            lastDistTime = data.time_ms;
            document.getElementById('distTime').textContent = `${data.time_ms}ms`;
        }

        if (lastSeqTime && lastDistTime) {
            const speedup = (lastSeqTime / lastDistTime).toFixed(2);
            document.getElementById('speedupValue').textContent = `${speedup}x`;
        }

        renderResults(data);
    } catch (e) {
        alert('Search failed');
    } finally {
        btn.textContent = oldText;
        btn.disabled = false;
    }
}

function renderResults(data) {
    resultsList.innerHTML = '';
    
    // Update Verdict Title
    const top = data.ranking[0];
    document.getElementById('topBecaName').textContent = top.beca;
    document.getElementById('confidenceScore').textContent = `${top.score.toFixed(0)}%`;
    document.getElementById('successRate').textContent = `${top.success_rate.toFixed(0)}%`;

    // Render Ranked List
    data.ranking.forEach((r, idx) => {
        const li = document.createElement('li');
        li.className = 'result-item';
        li.style.animation = `fadeInUp 0.3s ease-out ${idx * 0.1}s backwards`;
        
        li.innerHTML = `
            <div class="result-info" style="width: 100%">
                <div style="display: flex; justify-content: space-between; margin-bottom: 0.5rem">
                    <h3 style="margin:0">${r.beca}</h3>
                    <span style="font-weight:800; color:var(--accent)">${r.score.toFixed(1)}% Match</span>
                </div>
                <div style="width: 100%; height: 8px; background: rgba(0,0,0,0.3); border-radius: 4px; overflow: hidden">
                    <div style="width: ${r.score}%; height: 100%; background: var(--primary); transition: width 1s ease-out"></div>
                </div>
            </div>
        `;
        resultsList.appendChild(li);
    });
    resultsCard.classList.remove('hidden');
}

document.getElementById('kRange').oninput = (e) => {
    document.getElementById('kVal').textContent = e.target.value;
};

seqBtn.onclick = () => runSearch('sequential');
document.getElementById('recommendForm').onsubmit = (e) => {
    e.preventDefault();
    runSearch('distributed');
};
