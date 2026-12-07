Profile stress, base http://localhost:8080

| Route | Requests | p50 | p95 | p99 | max | errors |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| GET /recommendations/people | 4212 | 1.0 ms | 4.2 ms | 9.1 ms | 25.5 ms | 0.00% |
| GET /recommendations/projects | 2137 | 1.2 ms | 11.0 ms | 20.6 ms | 40.3 ms | 0.00% |
| GET /search/people | 3404 | 20.2 ms | 34.7 ms | 57.3 ms | 174.5 ms | 0.00% |
| GET /search/projects | 1789 | 20.5 ms | 36.1 ms | 55.2 ms | 85.1 ms | 0.00% |
| GET /search/posts | 1839 | 3.6 ms | 8.2 ms | 13.1 ms | 61.0 ms | 0.00% |
| POST /auth/login | 600 | 26.9 ms | 50.2 ms | 80.2 ms | 208.8 ms | 0.00% |
| POST /auth/refresh | 0 | 0.0 ms | 0.0 ms | 0.0 ms | 0.0 ms | 0.00% |
| GET /feed | 11030 | 1.0 ms | 2.7 ms | 5.3 ms | 23.3 ms | 0.00% |
| GET /notifications | 2199 | 0.3 ms | 0.9 ms | 2.1 ms | 7.1 ms | 0.00% |
| GET /notifications/unread-count | 43836 | 0.5 ms | 1.4 ms | 2.8 ms | 20.0 ms | 0.00% |
| GET /messages/unread-count | 43836 | 0.4 ms | 1.5 ms | 2.8 ms | 22.8 ms | 0.00% |
| GET /profiles/{id} | 6710 | 1.3 ms | 3.8 ms | 8.8 ms | 32.9 ms | 0.00% |
| GET /connections | 6762 | 0.6 ms | 1.8 ms | 4.3 ms | 18.7 ms | 0.00% |
| POST /messages/direct | 2138 | 5.1 ms | 9.2 ms | 21.1 ms | 53.1 ms | 0.00% |
| GET /conversations | 2216 | 0.5 ms | 1.8 ms | 3.6 ms | 9.2 ms | 0.00% |
| **all** | 132709 | 0.6 ms | 8.1 ms | 24.4 ms | 208.8 ms | 0.00% |

| Step (users) | Requests | p50 | p95 | p99 | max | errors |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| 100 | 7718 | 1.1 ms | 19.6 ms | 30.2 ms | 174.5 ms | 0.00% |
| 200 | 15860 | 0.8 ms | 10.4 ms | 26.5 ms | 87.5 ms | 0.00% |
| 300 | 23897 | 0.8 ms | 11.1 ms | 29.8 ms | 208.8 ms | 0.00% |
| 400 | 32234 | 0.6 ms | 6.7 ms | 22.3 ms | 124.4 ms | 0.00% |
| 600 | 52999 | 0.4 ms | 6.0 ms | 21.8 ms | 43.8 ms | 0.00% |

Step 100:

| Route | Requests | p50 | p95 | p99 | max | errors |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| GET /recommendations/people | 223 | 2.1 ms | 10.8 ms | 17.5 ms | 25.4 ms | 0.00% |
| GET /recommendations/projects | 126 | 4.5 ms | 18.4 ms | 30.1 ms | 40.3 ms | 0.00% |
| GET /search/people | 196 | 22.3 ms | 36.5 ms | 62.0 ms | 174.5 ms | 0.00% |
| GET /search/projects | 117 | 22.7 ms | 55.2 ms | 75.3 ms | 82.7 ms | 0.00% |
| GET /search/posts | 110 | 5.2 ms | 11.0 ms | 41.8 ms | 55.1 ms | 0.00% |
| POST /auth/login | 100 | 27.9 ms | 37.4 ms | 48.7 ms | 50.8 ms | 0.00% |
| POST /auth/refresh | 0 | 0.0 ms | 0.0 ms | 0.0 ms | 0.0 ms | 0.00% |
| GET /feed | 609 | 1.2 ms | 3.5 ms | 8.5 ms | 15.1 ms | 0.00% |
| GET /notifications | 127 | 0.5 ms | 1.4 ms | 2.8 ms | 3.5 ms | 0.00% |
| GET /notifications/unread-count | 2506 | 0.9 ms | 1.5 ms | 2.3 ms | 14.3 ms | 0.00% |
| GET /messages/unread-count | 2506 | 0.7 ms | 1.7 ms | 2.9 ms | 16.2 ms | 0.00% |
| GET /profiles/{id} | 405 | 1.7 ms | 4.8 ms | 7.0 ms | 8.6 ms | 0.00% |
| GET /connections | 448 | 0.8 ms | 2.1 ms | 3.2 ms | 6.5 ms | 0.00% |
| POST /messages/direct | 140 | 5.9 ms | 9.0 ms | 13.6 ms | 53.1 ms | 0.00% |
| GET /conversations | 105 | 1.2 ms | 3.1 ms | 3.6 ms | 5.4 ms | 0.00% |

Step 200:

| Route | Requests | p50 | p95 | p99 | max | errors |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| GET /recommendations/people | 485 | 1.3 ms | 4.7 ms | 7.0 ms | 17.5 ms | 0.00% |
| GET /recommendations/projects | 262 | 2.0 ms | 13.7 ms | 25.0 ms | 34.3 ms | 0.00% |
| GET /search/people | 397 | 20.9 ms | 47.9 ms | 64.5 ms | 87.5 ms | 0.00% |
| GET /search/projects | 209 | 20.9 ms | 41.9 ms | 60.0 ms | 73.7 ms | 0.00% |
| GET /search/posts | 220 | 4.3 ms | 11.6 ms | 17.1 ms | 61.0 ms | 0.00% |
| POST /auth/login | 100 | 27.0 ms | 36.7 ms | 42.1 ms | 64.9 ms | 0.00% |
| POST /auth/refresh | 0 | 0.0 ms | 0.0 ms | 0.0 ms | 0.0 ms | 0.00% |
| GET /feed | 1260 | 1.1 ms | 3.3 ms | 6.4 ms | 23.3 ms | 0.00% |
| GET /notifications | 279 | 0.3 ms | 1.1 ms | 2.5 ms | 3.0 ms | 0.00% |
| GET /notifications/unread-count | 5220 | 0.6 ms | 1.4 ms | 3.8 ms | 18.6 ms | 0.00% |
| GET /messages/unread-count | 5220 | 0.5 ms | 1.7 ms | 3.6 ms | 19.5 ms | 0.00% |
| GET /profiles/{id} | 806 | 1.4 ms | 4.2 ms | 11.8 ms | 22.8 ms | 0.00% |
| GET /connections | 848 | 0.7 ms | 1.9 ms | 4.2 ms | 11.4 ms | 0.00% |
| POST /messages/direct | 282 | 5.8 ms | 14.2 ms | 28.6 ms | 37.7 ms | 0.00% |
| GET /conversations | 272 | 0.6 ms | 2.0 ms | 2.5 ms | 4.7 ms | 0.00% |

Step 300:

| Route | Requests | p50 | p95 | p99 | max | errors |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| GET /recommendations/people | 784 | 1.2 ms | 6.1 ms | 10.7 ms | 25.5 ms | 0.00% |
| GET /recommendations/projects | 386 | 1.4 ms | 14.0 ms | 30.6 ms | 36.6 ms | 0.00% |
| GET /search/people | 628 | 21.4 ms | 51.8 ms | 63.0 ms | 92.1 ms | 0.00% |
| GET /search/projects | 316 | 21.4 ms | 48.6 ms | 70.6 ms | 85.1 ms | 0.00% |
| GET /search/posts | 355 | 4.3 ms | 10.6 ms | 16.8 ms | 26.4 ms | 0.00% |
| POST /auth/login | 100 | 30.0 ms | 85.2 ms | 140.6 ms | 208.8 ms | 0.00% |
| POST /auth/refresh | 0 | 0.0 ms | 0.0 ms | 0.0 ms | 0.0 ms | 0.00% |
| GET /feed | 2005 | 1.2 ms | 4.1 ms | 8.3 ms | 20.9 ms | 0.00% |
| GET /notifications | 390 | 0.3 ms | 1.5 ms | 3.1 ms | 7.1 ms | 0.00% |
| GET /notifications/unread-count | 7899 | 0.6 ms | 1.9 ms | 5.0 ms | 20.0 ms | 0.00% |
| GET /messages/unread-count | 7899 | 0.5 ms | 2.0 ms | 5.2 ms | 22.8 ms | 0.00% |
| GET /profiles/{id} | 1149 | 1.5 ms | 7.3 ms | 15.4 ms | 32.9 ms | 0.00% |
| GET /connections | 1220 | 0.7 ms | 3.4 ms | 7.9 ms | 18.7 ms | 0.00% |
| POST /messages/direct | 384 | 5.5 ms | 18.3 ms | 29.2 ms | 39.2 ms | 0.00% |
| GET /conversations | 382 | 0.6 ms | 3.3 ms | 7.0 ms | 9.2 ms | 0.00% |

Step 400:

| Route | Requests | p50 | p95 | p99 | max | errors |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| GET /recommendations/people | 1048 | 1.0 ms | 3.1 ms | 4.6 ms | 10.8 ms | 0.00% |
| GET /recommendations/projects | 527 | 1.1 ms | 8.8 ms | 10.6 ms | 17.8 ms | 0.00% |
| GET /search/people | 838 | 19.9 ms | 27.9 ms | 46.9 ms | 124.4 ms | 0.00% |
| GET /search/projects | 434 | 20.4 ms | 29.1 ms | 44.6 ms | 58.2 ms | 0.00% |
| GET /search/posts | 420 | 3.6 ms | 7.0 ms | 9.7 ms | 16.8 ms | 0.00% |
| POST /auth/login | 100 | 26.8 ms | 50.0 ms | 59.5 ms | 79.3 ms | 0.00% |
| POST /auth/refresh | 0 | 0.0 ms | 0.0 ms | 0.0 ms | 0.0 ms | 0.00% |
| GET /feed | 2741 | 1.0 ms | 2.3 ms | 4.2 ms | 11.8 ms | 0.00% |
| GET /notifications | 525 | 0.3 ms | 0.8 ms | 1.3 ms | 4.1 ms | 0.00% |
| GET /notifications/unread-count | 10678 | 0.4 ms | 1.3 ms | 1.8 ms | 14.3 ms | 0.00% |
| GET /messages/unread-count | 10678 | 0.4 ms | 1.4 ms | 1.9 ms | 11.7 ms | 0.00% |
| GET /profiles/{id} | 1645 | 1.3 ms | 3.0 ms | 6.8 ms | 19.0 ms | 0.00% |
| GET /connections | 1592 | 0.6 ms | 1.7 ms | 2.7 ms | 7.8 ms | 0.00% |
| POST /messages/direct | 505 | 4.9 ms | 7.4 ms | 13.9 ms | 28.9 ms | 0.00% |
| GET /conversations | 503 | 0.5 ms | 1.6 ms | 2.4 ms | 5.6 ms | 0.00% |

Step 600:

| Route | Requests | p50 | p95 | p99 | max | errors |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| GET /recommendations/people | 1672 | 1.0 ms | 3.1 ms | 4.0 ms | 7.4 ms | 0.00% |
| GET /recommendations/projects | 836 | 1.1 ms | 8.6 ms | 11.7 ms | 22.5 ms | 0.00% |
| GET /search/people | 1345 | 19.7 ms | 25.0 ms | 31.2 ms | 43.8 ms | 0.00% |
| GET /search/projects | 713 | 20.2 ms | 26.1 ms | 32.5 ms | 43.3 ms | 0.00% |
| GET /search/posts | 734 | 3.2 ms | 5.5 ms | 7.1 ms | 11.6 ms | 0.00% |
| POST /auth/login | 200 | 25.9 ms | 32.8 ms | 39.8 ms | 40.6 ms | 0.00% |
| POST /auth/refresh | 0 | 0.0 ms | 0.0 ms | 0.0 ms | 0.0 ms | 0.00% |
| GET /feed | 4415 | 0.9 ms | 1.7 ms | 3.0 ms | 8.0 ms | 0.00% |
| GET /notifications | 878 | 0.3 ms | 0.7 ms | 1.0 ms | 3.3 ms | 0.00% |
| GET /notifications/unread-count | 17533 | 0.4 ms | 1.2 ms | 1.4 ms | 8.0 ms | 0.00% |
| GET /messages/unread-count | 17533 | 0.4 ms | 1.2 ms | 1.6 ms | 9.8 ms | 0.00% |
| GET /profiles/{id} | 2705 | 1.2 ms | 2.3 ms | 4.7 ms | 24.5 ms | 0.00% |
| GET /connections | 2654 | 0.6 ms | 1.1 ms | 1.9 ms | 6.7 ms | 0.00% |
| POST /messages/direct | 827 | 4.5 ms | 6.8 ms | 10.1 ms | 24.9 ms | 0.00% |
| GET /conversations | 954 | 0.5 ms | 1.4 ms | 1.9 ms | 3.0 ms | 0.00% |

Rate limited (429): 0. Iterations: 43836. Throughput: 168.9 requests/s.
