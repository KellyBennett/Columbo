-- Tally named failures by guide check, then list one case's failures in order.
SELECT x.check_id, COUNT(*) AS failures, COUNT(DISTINCT x.case_id) AS cases
FROM case_failures x
GROUP BY x.check_id
ORDER BY x.check_id;
SELECT x.case_id, x.ordinal, x.check_id, x.ask, f.path, x.start_line, x.end_line,
       x.quote, x.cure
FROM case_failures x
JOIN files f ON f.id = x.file_id
WHERE :case_id IS NULL OR x.case_id = :case_id
ORDER BY x.case_id, x.ordinal;
