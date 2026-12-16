import http from 'k6/http';
import { check } from 'k6';

export const options = {
  scenarios: {
    payments: {
      executor: 'constant-arrival-rate',
      rate: Number(__ENV.RATE || 10),
      timeUnit: '1s',
      duration: __ENV.DURATION || '2m',
      preAllocatedVUs: 5,
      maxVUs: 32,
    },
  },
  thresholds: {
    http_req_failed: ['rate<0.01'],
    http_req_duration: ['p(95)<500'],
    checks: ['rate>0.99'],
    dropped_iterations: ['count==0'],
  },
};

export default function () {
  const res = http.post(
    (__ENV.BASE_URL || 'http://127.0.0.1:8081') + '/payments',
    JSON.stringify({accountId: 'demo', amountCents: 100, currency: 'GBP'}),
    {headers: {'Content-Type': 'application/json'}, redirects: 0, timeout: '6s'}
  );
  check(res, {
    'accepted with ledger ID': r => {
      if (r.status !== 200) return false;
      try {
        const payment = r.json();
        return payment.status === 'accepted' && !!payment.entryId;
      } catch (_) {
        return false;
      }
    },
  });
}
