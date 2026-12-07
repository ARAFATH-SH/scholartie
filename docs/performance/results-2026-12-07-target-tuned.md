Profile target, 200 users, hold 5m, base http://localhost:8080

| Route | Requests | p50 | p95 | p99 | max | errors |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| GET /recommendations/people | 1438 | 1.2 ms | 3.7 ms | 6.1 ms | 8.8 ms | 0.00% |
| GET /recommendations/projects | 739 | 1.9 ms | 12.3 ms | 14.7 ms | 21.0 ms | 0.00% |
| GET /search/people | 1147 | 20.9 ms | 67.0 ms | 96.4 ms | 128.5 ms | 0.00% |
| GET /search/projects | 592 | 12.1 ms | 64.5 ms | 90.3 ms | 100.5 ms | 0.00% |
| GET /search/posts | 551 | 5.0 ms | 50.2 ms | 66.1 ms | 113.6 ms | 0.00% |
| POST /auth/login | 200 | 29.3 ms | 42.8 ms | 49.6 ms | 54.6 ms | 0.00% |
| POST /auth/refresh | 0 | 0.0 ms | 0.0 ms | 0.0 ms | 0.0 ms | 0.00% |
| GET /feed | 3623 | 1.2 ms | 3.1 ms | 4.4 ms | 14.8 ms | 0.00% |
| GET /notifications | 714 | 0.4 ms | 1.2 ms | 2.2 ms | 4.9 ms | 0.00% |
| GET /notifications/unread-count | 14282 | 0.8 ms | 1.5 ms | 1.6 ms | 9.0 ms | 0.00% |
| GET /messages/unread-count | 14282 | 0.9 ms | 1.8 ms | 2.0 ms | 6.1 ms | 0.00% |
| GET /profiles/{id} | 2126 | 1.5 ms | 3.7 ms | 5.1 ms | 9.0 ms | 0.00% |
| GET /connections | 2167 | 0.7 ms | 2.1 ms | 2.6 ms | 8.3 ms | 0.00% |
| POST /messages/direct | 679 | 5.1 ms | 7.8 ms | 9.6 ms | 14.2 ms | 0.00% |
| GET /conversations | 706 | 0.9 ms | 2.5 ms | 4.4 ms | 7.7 ms | 0.00% |
| **all** | 43247 | 1.1 ms | 9.7 ms | 52.5 ms | 128.5 ms | 0.00% |

Rate limited (429): 0. Iterations: 14282. Throughput: 89.7 requests/s.
