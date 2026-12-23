-- name: SelectNowNs :one
SELECT (extract(epoch FROM now()) * 1000000000)::bigint AS now_ns;
