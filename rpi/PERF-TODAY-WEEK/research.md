# Research
- Today and week made 5 round trips: session check plus 4 in StudyState (user, courses, concepts, events). The queries are sub-millisecond; the cost is the trips (see rpi/PERF-READS/research.md).
- The 4 reads are independent (none uses another's result), so a pgx batch sends them in one trip. No index or schema change needed.
- The session check is middleware outside this unit's files and stays.
