Profile stress, base http://localhost:8080

| Route | Requests | p50 | p95 | p99 | max | errors |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| GET /recommendations/people | 4388 | 1.0 ms | 3.3 ms | 4.9 ms | 16.6 ms | 0.00% |
| GET /recommendations/projects | 2241 | 1.1 ms | 9.7 ms | 13.6 ms | 22.7 ms | 0.00% |
| GET /search/people | 3508 | 19.6 ms | 25.6 ms | 31.9 ms | 72.4 ms | 0.00% |
| GET /search/projects | 1717 | 20.3 ms | 27.9 ms | 45.9 ms | 97.3 ms | 0.00% |
| GET /search/posts | 1709 | 3.4 ms | 5.5 ms | 7.5 ms | 42.4 ms | 0.00% |
| POST /auth/login | 600 | 26.7 ms | 34.8 ms | 39.5 ms | 50.6 ms | 0.00% |
| POST /auth/refresh | 0 | 0.0 ms | 0.0 ms | 0.0 ms | 0.0 ms | 0.00% |
| GET /feed | 10927 | 1.0 ms | 2.3 ms | 3.3 ms | 11.7 ms | 0.00% |
| GET /notifications | 2196 | 0.3 ms | 0.9 ms | 1.3 ms | 4.5 ms | 0.00% |
| GET /notifications/unread-count | 43883 | 0.4 ms | 1.3 ms | 1.5 ms | 9.3 ms | 0.00% |
| GET /messages/unread-count | 43883 | 0.4 ms | 1.5 ms | 1.8 ms | 9.0 ms | 0.00% |
| GET /profiles/{id} | 6530 | 1.2 ms | 2.8 ms | 4.3 ms | 21.9 ms | 0.00% |
| GET /connections | 6868 | 0.6 ms | 1.7 ms | 2.2 ms | 5.1 ms | 0.00% |
| POST /messages/direct | 2167 | 4.9 ms | 7.1 ms | 9.4 ms | 24.3 ms | 0.00% |
| GET /conversations | 2232 | 0.6 ms | 1.9 ms | 2.7 ms | 6.7 ms | 0.00% |
| **all** | 132850 | 0.6 ms | 6.7 ms | 22.3 ms | 97.3 ms | 0.00% |

| Step (users) | Requests | p50 | p95 | p99 | max | errors |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| 100 | 7661 | 1.2 ms | 18.9 ms | 29.8 ms | 97.3 ms | 0.00% |
| 200 | 15863 | 0.9 ms | 9.1 ms | 22.8 ms | 57.3 ms | 0.00% |
| 300 | 24035 | 0.7 ms | 6.4 ms | 22.3 ms | 63.3 ms | 0.00% |
| 400 | 32158 | 0.5 ms | 6.1 ms | 21.7 ms | 43.8 ms | 0.00% |
| 600 | 53132 | 0.4 ms | 5.7 ms | 21.5 ms | 39.2 ms | 0.00% |

Step 100:

| Route | Requests | p50 | p95 | p99 | max | errors |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| GET /recommendations/people | 283 | 1.4 ms | 3.6 ms | 5.6 ms | 6.9 ms | 0.00% |
| GET /recommendations/projects | 147 | 2.4 ms | 14.2 ms | 18.2 ms | 20.7 ms | 0.00% |
| GET /search/people | 227 | 19.8 ms | 26.4 ms | 32.5 ms | 72.4 ms | 0.00% |
| GET /search/projects | 116 | 21.7 ms | 49.9 ms | 53.8 ms | 97.3 ms | 0.00% |
| GET /search/posts | 104 | 4.0 ms | 5.8 ms | 8.5 ms | 42.4 ms | 0.00% |
| POST /auth/login | 100 | 28.8 ms | 38.0 ms | 39.2 ms | 39.5 ms | 0.00% |
| POST /auth/refresh | 0 | 0.0 ms | 0.0 ms | 0.0 ms | 0.0 ms | 0.00% |
| GET /feed | 596 | 1.3 ms | 3.3 ms | 5.2 ms | 10.6 ms | 0.00% |
| GET /notifications | 114 | 0.8 ms | 1.9 ms | 2.2 ms | 2.4 ms | 0.00% |
| GET /notifications/unread-count | 2487 | 1.1 ms | 1.5 ms | 1.7 ms | 9.0 ms | 0.00% |
| GET /messages/unread-count | 2487 | 0.9 ms | 1.7 ms | 2.1 ms | 4.2 ms | 0.00% |
| GET /profiles/{id} | 337 | 1.7 ms | 3.7 ms | 6.5 ms | 21.9 ms | 0.00% |
| GET /connections | 431 | 0.8 ms | 2.1 ms | 3.0 ms | 4.2 ms | 0.00% |
| POST /messages/direct | 125 | 6.0 ms | 9.2 ms | 12.2 ms | 24.2 ms | 0.00% |
| GET /conversations | 107 | 1.6 ms | 3.1 ms | 5.8 ms | 6.7 ms | 0.00% |

Step 200:

| Route | Requests | p50 | p95 | p99 | max | errors |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| GET /recommendations/people | 519 | 1.1 ms | 3.7 ms | 5.0 ms | 5.8 ms | 0.00% |
| GET /recommendations/projects | 252 | 1.8 ms | 12.0 ms | 14.3 ms | 17.2 ms | 0.00% |
| GET /search/people | 455 | 19.7 ms | 24.2 ms | 31.1 ms | 41.6 ms | 0.00% |
| GET /search/projects | 204 | 20.5 ms | 27.9 ms | 48.7 ms | 57.3 ms | 0.00% |
| GET /search/posts | 227 | 3.7 ms | 5.6 ms | 9.0 ms | 12.0 ms | 0.00% |
| POST /auth/login | 100 | 27.2 ms | 34.6 ms | 45.1 ms | 50.6 ms | 0.00% |
| POST /auth/refresh | 0 | 0.0 ms | 0.0 ms | 0.0 ms | 0.0 ms | 0.00% |
| GET /feed | 1266 | 1.1 ms | 2.4 ms | 3.4 ms | 11.7 ms | 0.00% |
| GET /notifications | 289 | 0.3 ms | 1.0 ms | 1.1 ms | 1.8 ms | 0.00% |
| GET /notifications/unread-count | 5221 | 0.6 ms | 1.4 ms | 1.6 ms | 6.9 ms | 0.00% |
| GET /messages/unread-count | 5221 | 0.5 ms | 1.5 ms | 1.9 ms | 8.2 ms | 0.00% |
| GET /profiles/{id} | 739 | 1.3 ms | 2.9 ms | 4.4 ms | 8.7 ms | 0.00% |
| GET /connections | 839 | 0.6 ms | 1.8 ms | 2.2 ms | 3.8 ms | 0.00% |
| POST /messages/direct | 270 | 5.5 ms | 7.3 ms | 9.6 ms | 11.2 ms | 0.00% |
| GET /conversations | 261 | 0.6 ms | 1.9 ms | 2.7 ms | 4.9 ms | 0.00% |

Step 300:

| Route | Requests | p50 | p95 | p99 | max | errors |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| GET /recommendations/people | 813 | 1.0 ms | 3.2 ms | 4.6 ms | 8.6 ms | 0.00% |
| GET /recommendations/projects | 425 | 1.1 ms | 9.3 ms | 13.2 ms | 20.5 ms | 0.00% |
| GET /search/people | 617 | 19.9 ms | 25.7 ms | 38.1 ms | 58.2 ms | 0.00% |
| GET /search/projects | 327 | 20.2 ms | 26.2 ms | 48.9 ms | 63.3 ms | 0.00% |
| GET /search/posts | 304 | 3.5 ms | 5.4 ms | 6.9 ms | 8.2 ms | 0.00% |
| POST /auth/login | 100 | 26.8 ms | 34.5 ms | 41.1 ms | 45.7 ms | 0.00% |
| POST /auth/refresh | 0 | 0.0 ms | 0.0 ms | 0.0 ms | 0.0 ms | 0.00% |
| GET /feed | 1968 | 1.0 ms | 2.5 ms | 3.2 ms | 8.7 ms | 0.00% |
| GET /notifications | 399 | 0.3 ms | 0.9 ms | 1.2 ms | 4.5 ms | 0.00% |
| GET /notifications/unread-count | 7945 | 0.5 ms | 1.4 ms | 1.5 ms | 7.1 ms | 0.00% |
| GET /messages/unread-count | 7945 | 0.5 ms | 1.5 ms | 1.8 ms | 4.6 ms | 0.00% |
| GET /profiles/{id} | 1178 | 1.3 ms | 3.0 ms | 4.7 ms | 13.0 ms | 0.00% |
| GET /connections | 1221 | 0.6 ms | 1.8 ms | 2.2 ms | 3.0 ms | 0.00% |
| POST /messages/direct | 399 | 5.3 ms | 7.1 ms | 11.7 ms | 16.9 ms | 0.00% |
| GET /conversations | 394 | 0.6 ms | 1.8 ms | 2.3 ms | 4.1 ms | 0.00% |

Step 400:

| Route | Requests | p50 | p95 | p99 | max | errors |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| GET /recommendations/people | 989 | 1.0 ms | 3.3 ms | 4.9 ms | 16.6 ms | 0.00% |
| GET /recommendations/projects | 522 | 1.1 ms | 9.3 ms | 13.0 ms | 22.7 ms | 0.00% |
| GET /search/people | 879 | 19.6 ms | 26.5 ms | 32.1 ms | 43.8 ms | 0.00% |
| GET /search/projects | 408 | 20.2 ms | 26.9 ms | 32.3 ms | 37.8 ms | 0.00% |
| GET /search/posts | 384 | 3.4 ms | 5.5 ms | 7.8 ms | 14.2 ms | 0.00% |
| POST /auth/login | 100 | 25.9 ms | 34.9 ms | 39.6 ms | 40.7 ms | 0.00% |
| POST /auth/refresh | 0 | 0.0 ms | 0.0 ms | 0.0 ms | 0.0 ms | 0.00% |
| GET /feed | 2667 | 1.0 ms | 2.3 ms | 3.2 ms | 5.8 ms | 0.00% |
| GET /notifications | 470 | 0.3 ms | 0.9 ms | 1.1 ms | 1.2 ms | 0.00% |
| GET /notifications/unread-count | 10653 | 0.4 ms | 1.3 ms | 1.5 ms | 7.2 ms | 0.00% |
| GET /messages/unread-count | 10653 | 0.4 ms | 1.5 ms | 1.8 ms | 7.1 ms | 0.00% |
| GET /profiles/{id} | 1697 | 1.2 ms | 2.7 ms | 4.3 ms | 17.9 ms | 0.00% |
| GET /connections | 1628 | 0.6 ms | 1.7 ms | 2.0 ms | 4.8 ms | 0.00% |
| POST /messages/direct | 537 | 4.8 ms | 7.2 ms | 9.4 ms | 14.1 ms | 0.00% |
| GET /conversations | 571 | 0.6 ms | 1.8 ms | 2.8 ms | 4.8 ms | 0.00% |

Step 600:

| Route | Requests | p50 | p95 | p99 | max | errors |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| GET /recommendations/people | 1784 | 0.9 ms | 3.1 ms | 4.4 ms | 10.0 ms | 0.00% |
| GET /recommendations/projects | 895 | 1.1 ms | 8.6 ms | 11.9 ms | 15.0 ms | 0.00% |
| GET /search/people | 1330 | 19.4 ms | 25.8 ms | 30.9 ms | 39.2 ms | 0.00% |
| GET /search/projects | 662 | 20.1 ms | 25.1 ms | 29.7 ms | 35.6 ms | 0.00% |
| GET /search/posts | 690 | 3.2 ms | 5.2 ms | 6.8 ms | 13.4 ms | 0.00% |
| POST /auth/login | 200 | 26.1 ms | 31.6 ms | 35.8 ms | 37.6 ms | 0.00% |
| POST /auth/refresh | 0 | 0.0 ms | 0.0 ms | 0.0 ms | 0.0 ms | 0.00% |
| GET /feed | 4430 | 0.9 ms | 1.8 ms | 3.0 ms | 9.6 ms | 0.00% |
| GET /notifications | 924 | 0.3 ms | 0.8 ms | 1.1 ms | 4.1 ms | 0.00% |
| GET /notifications/unread-count | 17577 | 0.3 ms | 1.2 ms | 1.4 ms | 9.3 ms | 0.00% |
| GET /messages/unread-count | 17577 | 0.4 ms | 1.3 ms | 1.6 ms | 9.0 ms | 0.00% |
| GET /profiles/{id} | 2579 | 1.2 ms | 2.2 ms | 3.8 ms | 18.4 ms | 0.00% |
| GET /connections | 2749 | 0.5 ms | 1.4 ms | 2.0 ms | 5.1 ms | 0.00% |
| POST /messages/direct | 836 | 4.3 ms | 6.5 ms | 7.4 ms | 24.3 ms | 0.00% |
| GET /conversations | 899 | 0.5 ms | 1.6 ms | 2.2 ms | 5.4 ms | 0.00% |

Rate limited (429): 0. Iterations: 43883. Throughput: 169.0 requests/s.
