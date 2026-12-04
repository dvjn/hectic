# Values

## Times, Dates and Durations

| Kind | Made by | Meaning |
| --- | --- | --- |
| time | `q.now()`, task timestamps | A point in time. |
| date | `q.today()`, `f.date` fields | A calendar day with no time of day. |
| duration | `time.hours(n)`, `time.days(n)`, `time.weeks(n)` | A length of time. `n` may be negative or fractional. |

`q.now()` and `q.today()` are the moment and the day a function or query runs. Inside hooks, guards, computed fields, commands and jobs they are a time and a date like any other. In a query declared while the config loads, such as a view's, they stand for whenever the query runs, so `{ due = q.lt(q.today()) }` always means overdue. There they can only be shifted with durations: `q.now() - time.days(14)`.

Arithmetic:

- time − time → duration
- time ± duration → time
- date ± duration → date, for whole days only
- date − date → duration
- duration ± duration → duration, and duration × number → duration

Values of the same kind compare with `<`, `<=`, `>`, `>=` and `==`. Mixing a date and a time is an error.

A duration reads as a number with `d:hours()`, `d:days()` and `d:weeks()`, each truncated toward zero.

A date's day of the week is `d:weekday()`: `"monday"` to `"sunday"`.

## Users

`users.get(handle)` returns the user with that handle, or raises an error if there is none. A user has `handle` and `name`. Two user values are `==` when they are the same user. Tasks and cycles compare the same way.
