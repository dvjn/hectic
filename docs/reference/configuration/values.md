# Values

## Times, Dates and Durations

| Kind | Made by | Meaning |
| --- | --- | --- |
| time | `h.now()`, task timestamps | A point in time. |
| date | `h.today()`, `h.date` fields | A calendar day with no time of day. |
| duration | `h.hours(n)`, `h.days(n)`, `h.weeks(n)` | A length of time. `n` may be negative or fractional. |

Arithmetic:

- time − time → duration
- time ± duration → time
- date ± duration → date, for whole days only
- date − date → duration
- duration ± duration → duration, and duration × number → duration

Values of the same kind compare with `<`, `<=`, `>`, `>=` and `==`. Mixing a date and a time is an error.

A duration reads as a number with `d:hours()`, `d:days()` and `d:weeks()`, each truncated toward zero.

A date's day of the week is `d:weekday()`: `"monday"` to `"sunday"`.

Calling `h.now()` or `h.today()` makes a computed field time-based; see [Fields](fields.md#when-values-are-recalculated).

## Users

`h.user(handle)` returns the user with that handle, or raises an error if there is none. A user has `handle` and `name`. Two user values are `==` when they are the same user. Tasks and cycles compare the same way.

## `h.none`

Stands for "no value" where Lua's `nil` cannot: a table cannot hold `nil`, so `{ assignee = nil }` is the same as `{}`.

- In queries, matches tasks with no value: `h.tasks { assignee = h.none }`.
- In `task:update` and `h.create`, clears a value: `task:update { fields = { sprint = h.none } }`.

Reading an unset value from a task still gives `nil`.
