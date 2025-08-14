// Global chart instances and refresh interval
let topTermsChart, sentimentChart;
let refreshInterval;
let isConnected = true;

/**
 * Load data from the API and update the dashboard
 */
async function loadData() {
  try {
    const window = document.getElementById('timeWindow').value;
    
    if (!isConnected) {
      updateStatus(`Reconnecting...`);
    } else {
      updateStatus(`Fetching data for time window: ${window}...`);
    }
    
    const response = await fetch(`/api/top-terms?window=${window}`);
    
    if (!response.ok) {
      throw new Error(`HTTP ${response.status}`);
    }
    
    const data = await response.json();
    
    if (!isConnected) {
      isConnected = true;
      console.log('Connection restored');
    }
    
    if (!data || data.length === 0) {
      updateStatus('No data available yet. Waiting for Reddit posts...');
      return;
    }
    
    updateCharts(data);
    updateStats(data);
    const now = new Date();
    const timeString = now.toLocaleTimeString([], {
      hour12: true,
      hour: 'numeric',
      minute: '2-digit',
      second: '2-digit',
      timeZoneName: 'short'
    });
    updateStatus(`Last updated: ${timeString}`);

  } catch (error) {
    console.error('Connection error:', error);
    isConnected = false;
    updateStatus('Connection lost - will retry automatically');
    // Simple retry in 10 seconds - let the existing 30s interval handle it
  }
}

/**
 * Update the charts with new data
 * @param {Array} data - The API response data
 */
function updateCharts(data) {
  // Destroy existing charts
  if (topTermsChart) topTermsChart.destroy();
  if (sentimentChart) sentimentChart.destroy();
  
  // Sort data consistently by count (descending) to maintain column order
  const sortedData = [...data].sort((a, b) => b.count - a.count);
  
  const labels = sortedData.map(d => d.term);
  const counts = sortedData.map(d => d.count);
  const sentiments = sortedData.map(d => d.avg_sentiment);
  
  // Create top terms chart
  topTermsChart = new Chart(document.getElementById('topTermsChart'), {
    type: 'bar',
    data: {
      labels,
      datasets: [{
        label: 'Usage Count',
        data: counts,
        backgroundColor: 'rgba(255, 69, 0, 0.8)',
        borderColor: 'rgba(255, 69, 0, 1)',
        borderWidth: 1
      }]
    },
    options: {
      responsive: true,
      plugins: {
        legend: { display: false },
        tooltip: {
          callbacks: {
            title: (context) => `Term: ${context[0].label}`,
            label: (context) => `Usage Count: ${context.parsed.y}`
          }
        }
      },
      scales: {
        y: {
          beginAtZero: true,
          title: {
            display: true,
            text: 'Usage Count'
          }
        },
        x: {
          title: {
            display: true,
            text: 'Terms'
          }
        }
      }
    }
  });
  
  // Create sentiment chart with color-coding for positive/negative/neutral
  const sentimentColors = sentiments.map(s =>
    s > 0.05 ? 'rgba(255, 69, 0, 0.8)' :   // Orange for positive
    s < -0.05 ? 'rgba(0, 121, 211, 0.8)' : // Blue for negative  
    'rgba(128, 128, 128, 0.8)'             // Gray for neutral
  );
  
  sentimentChart = new Chart(document.getElementById('sentimentChart'), {
    type: 'bar',
    data: {
      labels,
      datasets: [{
        label: 'Avg Sentiment',
        data: sentiments,
        backgroundColor: sentimentColors,
        borderWidth: 1
      }]
    },
    options: {
      responsive: true,
      plugins: {
        legend: { display: false },
        tooltip: {
          callbacks: {
            title: (context) => `Term: ${context[0].label}`,
            label: (context) => {
              const value = context.parsed.y;
              const sentiment = value > 0.05 ? 'Positive' : value < -0.05 ? 'Negative' : 'Neutral';
              return `Sentiment: ${value.toFixed(2)} (${sentiment})`;
            }
          }
        }
      },
      scales: {
        y: {
          beginAtZero: true,
          title: {
            display: true,
            text: 'Sentiment Score'
          },
          ticks: {
            callback: function(value) {
              return value > 0 ? '+' + value.toFixed(2) : value.toFixed(2);
            }
          }
        },
        x: {
          title: {
            display: true,
            text: 'Terms'
          }
        }
      }
    }
  });
}

/**
 * Update the statistics cards
 * @param {Array} data - The API response data
 */
/**
 * Format large numbers with K/M/B abbreviations
 */
function formatNumber(num) {
  if (num >= 1000000000) {
    return (num / 1000000000).toFixed(1) + 'B';
  }
  if (num >= 1000000) {
    return (num / 1000000).toFixed(1) + 'M';
  }
  if (num >= 1000) {
    return (num / 1000).toFixed(1) + 'K';
  }
  return num.toString();
}

function updateStats(data) {
  const totalCount = data.reduce((sum, d) => sum + d.count, 0);
  const avgSentiment = totalCount > 0
    ? data.reduce((sum, d) => sum + d.avg_sentiment * d.count, 0) / totalCount
    : 0;
  const positiveTerms = data.filter(d => d.avg_sentiment > 0.05).length;
  const negativeTerms = data.filter(d => d.avg_sentiment < -0.05).length;
  const neutralTerms = data.filter(d => d.avg_sentiment >= -0.05 && d.avg_sentiment <= 0.05).length;
  
  document.getElementById('stats').innerHTML = `
    <div class="bg-white p-4 lg:p-6 rounded-xl text-center shadow-xl hover:shadow-2xl transition-all duration-300 transform hover:-translate-y-1 border border-orange-100">
      <div class="text-2xl lg:text-3xl font-bold text-orange-600 mb-2">${formatNumber(totalCount)}</div>
      <div class="text-sm lg:text-base text-gray-700 font-medium">Total Mentions</div>
    </div>
    <div class="bg-white p-4 lg:p-6 rounded-xl text-center shadow-xl hover:shadow-2xl transition-all duration-300 transform hover:-translate-y-1 border border-orange-100">
      <div class="text-2xl lg:text-3xl font-bold text-orange-600 mb-2">${data.length}</div>
      <div class="text-sm lg:text-base text-gray-700 font-medium">Active Terms</div>
    </div>
    <div class="bg-white p-4 lg:p-6 rounded-xl text-center shadow-xl hover:shadow-2xl transition-all duration-300 transform hover:-translate-y-1 border border-orange-100">
      <div class="text-2xl lg:text-3xl font-bold text-orange-600 mb-2">${avgSentiment >= 0 ? '+' : ''}${avgSentiment.toFixed(2)}</div>
      <div class="text-sm lg:text-base text-gray-700 font-medium">Overall Sentiment</div>
    </div>
    <div class="bg-white p-4 lg:p-6 rounded-xl text-center shadow-xl hover:shadow-2xl transition-all duration-300 transform hover:-translate-y-1 border border-orange-100">
      <div class="text-lg lg:text-xl font-bold mb-1 flex justify-center items-center space-x-1">
        <span class="text-orange-600">${positiveTerms}</span>
        <span class="text-gray-400">/</span>
        <span class="text-gray-500">${neutralTerms}</span>
        <span class="text-gray-400">/</span>
        <span class="text-blue-600">${negativeTerms}</span>
      </div>
      <div class="text-xs lg:text-sm text-gray-700 font-medium">Pos/Neu/Neg</div>
    </div>
  `;
}

/**
 * Update the status message
 * @param {string} message - The status message to display
 */
function updateStatus(message) {
  document.getElementById('status').textContent = message;
}

/**
 * Setup refresh functionality
 */

function refreshData() {
  loadData();
}

function setupAutoRefresh() {
  const checkbox = document.getElementById('autoRefresh');
  
  if (refreshInterval) {
    clearInterval(refreshInterval);
  }
  
  if (checkbox.checked) {
    refreshInterval = setInterval(loadData, 30000); // Refresh every 30 seconds
  }
}

/**
 * Initialize the application
 */

function initializeApp() {
  document.getElementById('timeWindow').addEventListener('change', loadData);
  document.getElementById('autoRefresh').addEventListener('change', setupAutoRefresh);
  
  loadData();
  setupAutoRefresh();
  
  console.log('ngmindex dashboard initialized');
}

document.addEventListener('DOMContentLoaded', initializeApp);
