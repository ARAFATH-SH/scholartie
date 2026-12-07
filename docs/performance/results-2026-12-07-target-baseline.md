Profile target, 200 users, hold 5m, base http://localhost:8080

| Route | Requests | p50 | p95 | p99 | max | errors |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| GET /recommendations/people | 1465 | 1.3 ms | 6.7 ms | 12.8 ms | 71.4 ms | 0.00% |
| GET /recommendations/projects | 690 | 2.0 ms | 16.3 ms | 35.4 ms | 88.7 ms | 0.00% |
| GET /search/people | 1155 | 24.1 ms | 82.8 ms | 115.3 ms | 637.0 ms | 0.00% |
| GET /search/projects | 565 | 22.4 ms | 106.6 ms | 353.7 ms | 1.21 s | 0.00% |
| GET /search/posts | 561 | 106.2 ms | 248.1 ms | 326.9 ms | 569.3 ms | 0.00% |
| POST /auth/login | 200 | 28.8 ms | 41.9 ms | 54.1 ms | 72.2 ms | 0.00% |
| POST /auth/refresh | 0 | 0.0 ms | 0.0 ms | 0.0 ms | 0.0 ms | 0.00% |
| GET /feed | 3623 | 1.2 ms | 5.2 ms | 13.5 ms | 75.3 ms | 0.00% |
| GET /notifications | 656 | 0.3 ms | 1.6 ms | 5.1 ms | 21.3 ms | 0.00% |
| GET /notifications/unread-count | 14263 | 0.6 ms | 1.9 ms | 6.7 ms | 36.7 ms | 0.00% |
| GET /messages/unread-count | 14263 | 0.6 ms | 2.2 ms | 6.5 ms | 71.6 ms | 0.00% |
| GET /profiles/{id} | 2154 | 1.6 ms | 7.8 ms | 17.4 ms | 113.6 ms | 0.00% |
| GET /connections | 2190 | 0.7 ms | 2.6 ms | 8.2 ms | 77.2 ms | 0.00% |
| POST /messages/direct | 716 | 5.8 ms | 20.0 ms | 46.6 ms | 123.8 ms | 0.00% |
| GET /conversations | 688 | 0.6 ms | 3.1 ms | 8.4 ms | 28.0 ms | 0.00% |
| **all** | 43190 | 0.9 ms | 20.8 ms | 99.5 ms | 1.21 s | 0.00% |

Rate limited (429): 0. Iterations: 14263. Throughput: 89.1 requests/s.
