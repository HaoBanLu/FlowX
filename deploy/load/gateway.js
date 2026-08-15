import http from 'k6/http';
import { check } from 'k6';

const rate = Number(__ENV.FLOWX_RATE || 1000);
export const options = {
  scenarios: { gateway: { executor: 'constant-arrival-rate', rate, timeUnit: '1s', duration: __ENV.FLOWX_DURATION || '60s', preAllocatedVUs: Math.max(50, Math.ceil(rate / 20)), maxVUs: Math.max(500, Math.ceil(rate / 2)) } },
  thresholds: { http_req_duration: ['p(95)<30', 'p(99)<80'], http_req_failed: ['rate<0.0001'] },
  discardResponseBodies: true,
};
export default function () {
  const res = http.get(`${__ENV.FLOWX_TARGET}?sub1=load-${__VU}`, { redirects: 0, headers: { 'User-Agent': 'FlowX-k6/1.0', Referer: 'https://load.test/' } });
  check(res, { 'redirected or capped safely': r => r.status === 302 || r.status === 429 });
}
