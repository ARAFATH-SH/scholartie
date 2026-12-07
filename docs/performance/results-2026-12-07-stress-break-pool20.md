Profile stress, base http://localhost:8080

| Route | Requests | p50 | p95 | p99 | max | errors |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| GET /recommendations/people | 29080 | 10.6 ms | 854.9 ms | 1.27 s | 1.78 s | 0.00% |
| GET /recommendations/projects | 14538 | 23.3 ms | 665.7 ms | 1.02 s | 1.75 s | 0.00% |
| GET /search/people | 23119 | 318.6 ms | 1.83 s | 2.00 s | 2.42 s | 0.00% |
| GET /search/projects | 11617 | 217.0 ms | 1.72 s | 1.86 s | 2.17 s | 0.00% |
| GET /search/posts | 11726 | 371.4 ms | 1.72 s | 1.91 s | 2.31 s | 0.00% |
| POST /auth/login | 4000 | 51.9 ms | 769.9 ms | 1.15 s | 1.28 s | 0.00% |
| POST /auth/refresh | 0 | 0.0 ms | 0.0 ms | 0.0 ms | 0.0 ms | 0.00% |
| GET /feed | 72197 | 11.0 ms | 298.2 ms | 446.6 ms | 663.9 ms | 0.00% |
| GET /notifications | 14317 | 3.0 ms | 287.6 ms | 444.7 ms | 623.7 ms | 0.00% |
| GET /notifications/unread-count | 289555 | 2.9 ms | 293.5 ms | 427.0 ms | 724.8 ms | 0.00% |
| GET /messages/unread-count | 289555 | 4.4 ms | 575.6 ms | 850.4 ms | 1.23 s | 0.00% |
| GET /profiles/{id} | 43345 | 19.8 ms | 3.37 s | 5.37 s | 7.00 s | 0.00% |
| GET /connections | 45076 | 6.6 ms | 298.9 ms | 459.9 ms | 645.6 ms | 0.00% |
| POST /messages/direct | 13876 | 39.2 ms | 2.76 s | 4.32 s | 5.81 s | 0.00% |
| GET /conversations | 14664 | 4.2 ms | 288.5 ms | 413.7 ms | 619.0 ms | 0.00% |
| **all** | 876666 | 9.7 ms | 728.6 ms | 2.27 s | 7.00 s | 0.00% |

| Step (users) | Requests | p50 | p95 | p99 | max | errors |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| 1000 | 85295 | 0.7 ms | 20.1 ms | 70.0 ms | 317.9 ms | 0.00% |
| 2000 | 181390 | 1.3 ms | 35.0 ms | 1.51 s | 1.85 s | 0.00% |
| 3000 | 273151 | 4.4 ms | 196.4 ms | 1.54 s | 2.05 s | 0.00% |
| 4000 | 336829 | 240.0 ms | 1.68 s | 3.13 s | 7.00 s | 0.00% |

Step 1000:

| Route | Requests | p50 | p95 | p99 | max | errors |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| GET /recommendations/people | 2803 | 1.5 ms | 5.7 ms | 8.4 ms | 31.7 ms | 0.00% |
| GET /recommendations/projects | 1375 | 2.0 ms | 16.2 ms | 23.0 ms | 51.3 ms | 0.00% |
| GET /search/people | 2155 | 30.0 ms | 119.0 ms | 190.0 ms | 259.3 ms | 0.00% |
| GET /search/projects | 1216 | 31.2 ms | 130.0 ms | 206.0 ms | 317.9 ms | 0.00% |
| GET /search/posts | 1082 | 5.4 ms | 99.8 ms | 156.1 ms | 255.6 ms | 0.00% |
| POST /auth/login | 1000 | 25.9 ms | 42.0 ms | 52.1 ms | 77.9 ms | 0.00% |
| POST /auth/refresh | 0 | 0.0 ms | 0.0 ms | 0.0 ms | 0.0 ms | 0.00% |
| GET /feed | 6946 | 1.2 ms | 3.2 ms | 5.9 ms | 81.2 ms | 0.00% |
| GET /notifications | 1372 | 0.3 ms | 1.1 ms | 1.9 ms | 5.6 ms | 0.00% |
| GET /notifications/unread-count | 27765 | 0.4 ms | 1.1 ms | 2.1 ms | 36.0 ms | 0.00% |
| GET /messages/unread-count | 27765 | 0.5 ms | 1.4 ms | 2.8 ms | 35.6 ms | 0.00% |
| GET /profiles/{id} | 4172 | 1.7 ms | 4.7 ms | 8.6 ms | 67.7 ms | 0.00% |
| GET /connections | 4936 | 0.7 ms | 2.0 ms | 4.1 ms | 26.4 ms | 0.00% |
| POST /messages/direct | 1312 | 5.5 ms | 11.8 ms | 20.8 ms | 57.5 ms | 0.00% |
| GET /conversations | 1396 | 0.7 ms | 2.3 ms | 4.2 ms | 24.0 ms | 0.00% |

Step 2000:

| Route | Requests | p50 | p95 | p99 | max | errors |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| GET /recommendations/people | 6154 | 2.9 ms | 11.6 ms | 27.2 ms | 167.3 ms | 0.00% |
| GET /recommendations/projects | 2987 | 3.7 ms | 27.5 ms | 58.2 ms | 303.9 ms | 0.00% |
| GET /search/people | 4821 | 51.4 ms | 1.56 s | 1.58 s | 1.85 s | 0.00% |
| GET /search/projects | 2308 | 52.7 ms | 1.51 s | 1.52 s | 1.55 s | 0.00% |
| GET /search/posts | 2431 | 9.7 ms | 1.51 s | 1.52 s | 1.56 s | 0.00% |
| POST /auth/login | 1000 | 47.8 ms | 67.5 ms | 92.5 ms | 132.3 ms | 0.00% |
| POST /auth/refresh | 0 | 0.0 ms | 0.0 ms | 0.0 ms | 0.0 ms | 0.00% |
| GET /feed | 14926 | 3.0 ms | 9.1 ms | 17.1 ms | 107.8 ms | 0.00% |
| GET /notifications | 2868 | 0.8 ms | 2.9 ms | 8.9 ms | 35.6 ms | 0.00% |
| GET /notifications/unread-count | 59798 | 0.8 ms | 2.8 ms | 6.6 ms | 85.0 ms | 0.00% |
| GET /messages/unread-count | 59797 | 1.1 ms | 4.0 ms | 9.1 ms | 92.5 ms | 0.00% |
| GET /profiles/{id} | 8915 | 4.4 ms | 15.7 ms | 31.3 ms | 338.9 ms | 0.00% |
| GET /connections | 9469 | 1.7 ms | 6.2 ms | 13.7 ms | 67.8 ms | 0.00% |
| POST /messages/direct | 2929 | 11.5 ms | 32.3 ms | 58.6 ms | 344.0 ms | 0.00% |
| GET /conversations | 2987 | 1.3 ms | 4.1 ms | 9.9 ms | 60.1 ms | 0.00% |

Step 3000:

| Route | Requests | p50 | p95 | p99 | max | errors |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| GET /recommendations/people | 8957 | 7.7 ms | 273.4 ms | 379.6 ms | 566.7 ms | 0.00% |
| GET /recommendations/projects | 4558 | 10.2 ms | 218.4 ms | 382.3 ms | 620.9 ms | 0.00% |
| GET /search/people | 7222 | 145.6 ms | 1.69 s | 1.80 s | 2.00 s | 0.00% |
| GET /search/projects | 3567 | 131.1 ms | 1.55 s | 1.64 s | 1.75 s | 0.00% |
| GET /search/posts | 3675 | 39.9 ms | 1.55 s | 1.63 s | 1.73 s | 0.00% |
| POST /auth/login | 1000 | 66.2 ms | 305.9 ms | 388.7 ms | 480.1 ms | 0.00% |
| POST /auth/refresh | 0 | 0.0 ms | 0.0 ms | 0.0 ms | 0.0 ms | 0.00% |
| GET /feed | 22563 | 8.8 ms | 100.0 ms | 146.4 ms | 236.0 ms | 0.00% |
| GET /notifications | 4521 | 2.0 ms | 88.5 ms | 130.5 ms | 215.1 ms | 0.00% |
| GET /notifications/unread-count | 90400 | 2.1 ms | 91.0 ms | 139.3 ms | 230.5 ms | 0.00% |
| GET /messages/unread-count | 90387 | 3.3 ms | 176.9 ms | 254.3 ms | 421.7 ms | 0.00% |
| GET /profiles/{id} | 13668 | 15.9 ms | 1.18 s | 1.63 s | 2.05 s | 0.00% |
| GET /connections | 13718 | 5.6 ms | 96.8 ms | 144.2 ms | 232.1 ms | 0.00% |
| POST /messages/direct | 4355 | 33.0 ms | 914.2 ms | 1.27 s | 1.72 s | 0.00% |
| GET /conversations | 4560 | 2.9 ms | 89.8 ms | 138.0 ms | 211.2 ms | 0.00% |

Step 4000:

| Route | Requests | p50 | p95 | p99 | max | errors |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| GET /recommendations/people | 11166 | 480.8 ms | 1.04 s | 1.59 s | 1.78 s | 0.00% |
| GET /recommendations/projects | 5618 | 356.6 ms | 896.6 ms | 1.16 s | 1.75 s | 0.00% |
| GET /search/people | 8921 | 588.9 ms | 1.93 s | 2.09 s | 2.42 s | 0.00% |
| GET /search/projects | 4526 | 367.4 ms | 1.81 s | 1.93 s | 2.17 s | 0.00% |
| GET /search/posts | 4538 | 889.5 ms | 1.83 s | 2.08 s | 2.31 s | 0.00% |
| POST /auth/login | 1000 | 504.2 ms | 1.10 s | 1.22 s | 1.28 s | 0.00% |
| POST /auth/refresh | 0 | 0.0 ms | 0.0 ms | 0.0 ms | 0.0 ms | 0.00% |
| GET /feed | 27762 | 169.8 ms | 377.1 ms | 557.5 ms | 663.9 ms | 0.00% |
| GET /notifications | 5556 | 163.3 ms | 371.3 ms | 552.3 ms | 623.7 ms | 0.00% |
| GET /notifications/unread-count | 111592 | 162.8 ms | 366.4 ms | 551.1 ms | 724.8 ms | 0.00% |
| GET /messages/unread-count | 111606 | 317.1 ms | 711.5 ms | 1.09 s | 1.23 s | 0.00% |
| GET /profiles/{id} | 16590 | 1.98 s | 4.17 s | 6.32 s | 7.00 s | 0.00% |
| GET /connections | 16953 | 168.3 ms | 382.2 ms | 562.1 ms | 645.6 ms | 0.00% |
| POST /messages/direct | 5280 | 1.60 s | 3.47 s | 5.06 s | 5.81 s | 0.00% |
| GET /conversations | 5721 | 160.3 ms | 355.3 ms | 539.7 ms | 619.0 ms | 0.00% |

Rate limited (429): 0. Iterations: 289555. Throughput: 1156.2 requests/s.
