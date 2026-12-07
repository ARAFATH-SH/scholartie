Profile stress, base http://localhost:8080

| Route | Requests | p50 | p95 | p99 | max | errors |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| GET /recommendations/people | 4368 | 1.0 ms | 3.2 ms | 4.5 ms | 9.0 ms | 0.00% |
| GET /recommendations/projects | 2095 | 1.2 ms | 9.8 ms | 13.4 ms | 21.6 ms | 0.00% |
| GET /search/people | 3649 | 19.5 ms | 24.6 ms | 30.1 ms | 52.4 ms | 0.00% |
| GET /search/projects | 1770 | 20.2 ms | 28.8 ms | 48.6 ms | 85.4 ms | 0.00% |
| GET /search/posts | 1811 | 3.4 ms | 5.3 ms | 7.6 ms | 45.6 ms | 0.00% |
| POST /auth/login | 600 | 26.3 ms | 36.3 ms | 38.7 ms | 55.3 ms | 0.00% |
| POST /auth/refresh | 0 | 0.0 ms | 0.0 ms | 0.0 ms | 0.0 ms | 0.00% |
| GET /feed | 10922 | 1.0 ms | 2.6 ms | 3.5 ms | 14.2 ms | 0.00% |
| GET /notifications | 2293 | 0.3 ms | 1.0 ms | 1.4 ms | 3.7 ms | 0.00% |
| GET /notifications/unread-count | 43899 | 0.4 ms | 1.4 ms | 1.5 ms | 8.7 ms | 0.00% |
| GET /messages/unread-count | 43899 | 0.4 ms | 1.6 ms | 1.9 ms | 10.6 ms | 0.00% |
| GET /profiles/{id} | 6629 | 1.2 ms | 3.0 ms | 4.4 ms | 16.9 ms | 0.00% |
| GET /connections | 6635 | 0.6 ms | 1.8 ms | 2.3 ms | 6.7 ms | 0.00% |
| POST /messages/direct | 2170 | 5.1 ms | 7.2 ms | 9.9 ms | 23.0 ms | 0.00% |
| GET /conversations | 2157 | 0.6 ms | 2.0 ms | 2.9 ms | 6.7 ms | 0.00% |
| **all** | 132898 | 0.6 ms | 7.5 ms | 22.1 ms | 85.4 ms | 0.00% |

| Step (users) | Requests | p50 | p95 | p99 | max | errors |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| 100 | 7652 | 1.3 ms | 15.2 ms | 29.1 ms | 85.4 ms | 0.00% |
| 200 | 15848 | 1.1 ms | 12.1 ms | 23.7 ms | 52.7 ms | 0.00% |
| 300 | 24035 | 0.8 ms | 6.7 ms | 22.1 ms | 61.8 ms | 0.00% |
| 400 | 32360 | 0.6 ms | 6.6 ms | 21.3 ms | 61.7 ms | 0.00% |
| 600 | 53002 | 0.4 ms | 6.3 ms | 21.5 ms | 43.7 ms | 0.00% |

Step 100:

| Route | Requests | p50 | p95 | p99 | max | errors |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| GET /recommendations/people | 249 | 1.6 ms | 3.8 ms | 5.5 ms | 6.4 ms | 0.00% |
| GET /recommendations/projects | 136 | 2.3 ms | 13.1 ms | 15.4 ms | 21.6 ms | 0.00% |
| GET /search/people | 192 | 20.1 ms | 26.4 ms | 31.1 ms | 52.4 ms | 0.00% |
| GET /search/projects | 94 | 22.9 ms | 51.6 ms | 64.1 ms | 85.4 ms | 0.00% |
| GET /search/posts | 103 | 4.2 ms | 6.9 ms | 8.5 ms | 45.6 ms | 0.00% |
| POST /auth/login | 100 | 29.1 ms | 38.1 ms | 47.9 ms | 55.3 ms | 0.00% |
| POST /auth/refresh | 0 | 0.0 ms | 0.0 ms | 0.0 ms | 0.0 ms | 0.00% |
| GET /feed | 647 | 1.7 ms | 3.5 ms | 6.1 ms | 13.9 ms | 0.00% |
| GET /notifications | 125 | 0.8 ms | 2.2 ms | 2.7 ms | 3.7 ms | 0.00% |
| GET /notifications/unread-count | 2484 | 1.2 ms | 1.5 ms | 1.8 ms | 6.7 ms | 0.00% |
| GET /messages/unread-count | 2484 | 1.3 ms | 1.9 ms | 2.2 ms | 4.2 ms | 0.00% |
| GET /profiles/{id} | 371 | 2.1 ms | 4.3 ms | 6.0 ms | 10.2 ms | 0.00% |
| GET /connections | 449 | 1.0 ms | 2.4 ms | 3.0 ms | 6.7 ms | 0.00% |
| POST /messages/direct | 95 | 6.3 ms | 11.2 ms | 12.4 ms | 14.6 ms | 0.00% |
| GET /conversations | 123 | 1.6 ms | 3.1 ms | 5.1 ms | 6.7 ms | 0.00% |

Step 200:

| Route | Requests | p50 | p95 | p99 | max | errors |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| GET /recommendations/people | 546 | 1.3 ms | 3.6 ms | 5.2 ms | 7.1 ms | 0.00% |
| GET /recommendations/projects | 249 | 2.0 ms | 12.4 ms | 15.5 ms | 18.7 ms | 0.00% |
| GET /search/people | 456 | 19.7 ms | 24.6 ms | 28.7 ms | 30.2 ms | 0.00% |
| GET /search/projects | 219 | 20.2 ms | 30.6 ms | 48.2 ms | 52.7 ms | 0.00% |
| GET /search/posts | 183 | 3.8 ms | 6.2 ms | 11.1 ms | 11.3 ms | 0.00% |
| POST /auth/login | 100 | 27.7 ms | 37.2 ms | 39.0 ms | 39.8 ms | 0.00% |
| POST /auth/refresh | 0 | 0.0 ms | 0.0 ms | 0.0 ms | 0.0 ms | 0.00% |
| GET /feed | 1252 | 1.1 ms | 2.9 ms | 3.8 ms | 14.2 ms | 0.00% |
| GET /notifications | 259 | 0.3 ms | 1.1 ms | 2.1 ms | 2.2 ms | 0.00% |
| GET /notifications/unread-count | 5216 | 0.8 ms | 1.4 ms | 1.6 ms | 5.8 ms | 0.00% |
| GET /messages/unread-count | 5216 | 0.7 ms | 1.7 ms | 1.9 ms | 5.7 ms | 0.00% |
| GET /profiles/{id} | 800 | 1.4 ms | 3.4 ms | 4.4 ms | 5.0 ms | 0.00% |
| GET /connections | 852 | 0.7 ms | 2.0 ms | 2.5 ms | 3.1 ms | 0.00% |
| POST /messages/direct | 255 | 5.5 ms | 7.7 ms | 9.8 ms | 11.8 ms | 0.00% |
| GET /conversations | 245 | 0.8 ms | 2.4 ms | 3.6 ms | 5.1 ms | 0.00% |

Step 300:

| Route | Requests | p50 | p95 | p99 | max | errors |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| GET /recommendations/people | 754 | 1.0 ms | 3.4 ms | 4.7 ms | 6.6 ms | 0.00% |
| GET /recommendations/projects | 397 | 1.2 ms | 9.7 ms | 12.7 ms | 13.7 ms | 0.00% |
| GET /search/people | 652 | 19.4 ms | 25.3 ms | 30.3 ms | 43.6 ms | 0.00% |
| GET /search/projects | 318 | 20.4 ms | 28.7 ms | 41.6 ms | 61.8 ms | 0.00% |
| GET /search/posts | 313 | 3.5 ms | 5.4 ms | 7.0 ms | 9.1 ms | 0.00% |
| POST /auth/login | 100 | 26.0 ms | 36.4 ms | 38.6 ms | 38.9 ms | 0.00% |
| POST /auth/refresh | 0 | 0.0 ms | 0.0 ms | 0.0 ms | 0.0 ms | 0.00% |
| GET /feed | 2011 | 1.0 ms | 2.7 ms | 3.5 ms | 14.0 ms | 0.00% |
| GET /notifications | 431 | 0.3 ms | 1.0 ms | 1.2 ms | 2.1 ms | 0.00% |
| GET /notifications/unread-count | 7945 | 0.5 ms | 1.4 ms | 1.5 ms | 4.0 ms | 0.00% |
| GET /messages/unread-count | 7945 | 0.5 ms | 1.6 ms | 1.9 ms | 7.6 ms | 0.00% |
| GET /profiles/{id} | 1242 | 1.2 ms | 3.0 ms | 4.1 ms | 14.1 ms | 0.00% |
| GET /connections | 1185 | 0.6 ms | 1.9 ms | 2.3 ms | 3.8 ms | 0.00% |
| POST /messages/direct | 373 | 5.3 ms | 7.2 ms | 9.1 ms | 10.7 ms | 0.00% |
| GET /conversations | 369 | 0.7 ms | 2.0 ms | 2.6 ms | 3.5 ms | 0.00% |

Step 400:

| Route | Requests | p50 | p95 | p99 | max | errors |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| GET /recommendations/people | 1046 | 1.0 ms | 3.1 ms | 4.2 ms | 9.0 ms | 0.00% |
| GET /recommendations/projects | 471 | 1.1 ms | 9.1 ms | 12.4 ms | 16.2 ms | 0.00% |
| GET /search/people | 895 | 19.4 ms | 23.6 ms | 31.2 ms | 44.6 ms | 0.00% |
| GET /search/projects | 449 | 20.1 ms | 27.4 ms | 42.9 ms | 61.7 ms | 0.00% |
| GET /search/posts | 460 | 3.2 ms | 5.1 ms | 5.9 ms | 10.4 ms | 0.00% |
| POST /auth/login | 100 | 25.8 ms | 32.0 ms | 36.7 ms | 37.5 ms | 0.00% |
| POST /auth/refresh | 0 | 0.0 ms | 0.0 ms | 0.0 ms | 0.0 ms | 0.00% |
| GET /feed | 2632 | 1.0 ms | 2.3 ms | 3.0 ms | 11.6 ms | 0.00% |
| GET /notifications | 557 | 0.3 ms | 0.9 ms | 1.0 ms | 1.7 ms | 0.00% |
| GET /notifications/unread-count | 10720 | 0.4 ms | 1.3 ms | 1.5 ms | 8.7 ms | 0.00% |
| GET /messages/unread-count | 10720 | 0.4 ms | 1.5 ms | 1.8 ms | 10.6 ms | 0.00% |
| GET /profiles/{id} | 1644 | 1.2 ms | 2.8 ms | 4.4 ms | 13.8 ms | 0.00% |
| GET /connections | 1550 | 0.6 ms | 1.8 ms | 2.2 ms | 2.8 ms | 0.00% |
| POST /messages/direct | 568 | 4.8 ms | 6.6 ms | 8.6 ms | 13.9 ms | 0.00% |
| GET /conversations | 548 | 0.6 ms | 1.8 ms | 2.7 ms | 4.8 ms | 0.00% |

Step 600:

| Route | Requests | p50 | p95 | p99 | max | errors |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| GET /recommendations/people | 1773 | 0.9 ms | 3.0 ms | 3.8 ms | 8.2 ms | 0.00% |
| GET /recommendations/projects | 842 | 1.1 ms | 8.9 ms | 12.6 ms | 18.9 ms | 0.00% |
| GET /search/people | 1454 | 19.4 ms | 24.0 ms | 29.3 ms | 41.6 ms | 0.00% |
| GET /search/projects | 690 | 20.0 ms | 25.4 ms | 30.8 ms | 33.6 ms | 0.00% |
| GET /search/posts | 752 | 3.2 ms | 4.8 ms | 6.8 ms | 13.9 ms | 0.00% |
| POST /auth/login | 200 | 25.7 ms | 32.0 ms | 37.4 ms | 43.7 ms | 0.00% |
| POST /auth/refresh | 0 | 0.0 ms | 0.0 ms | 0.0 ms | 0.0 ms | 0.00% |
| GET /feed | 4380 | 0.9 ms | 1.9 ms | 3.0 ms | 4.8 ms | 0.00% |
| GET /notifications | 921 | 0.3 ms | 0.8 ms | 1.0 ms | 1.8 ms | 0.00% |
| GET /notifications/unread-count | 17534 | 0.3 ms | 1.2 ms | 1.4 ms | 7.5 ms | 0.00% |
| GET /messages/unread-count | 17534 | 0.4 ms | 1.3 ms | 1.7 ms | 10.1 ms | 0.00% |
| GET /profiles/{id} | 2572 | 1.2 ms | 2.2 ms | 3.7 ms | 16.9 ms | 0.00% |
| GET /connections | 2599 | 0.5 ms | 1.3 ms | 2.0 ms | 3.0 ms | 0.00% |
| POST /messages/direct | 879 | 4.3 ms | 6.5 ms | 7.8 ms | 23.0 ms | 0.00% |
| GET /conversations | 872 | 0.6 ms | 1.6 ms | 2.3 ms | 5.4 ms | 0.00% |

Rate limited (429): 0. Iterations: 43899. Throughput: 169.1 requests/s.
