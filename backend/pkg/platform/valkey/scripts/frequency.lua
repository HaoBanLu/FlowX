-- KEYS[1] frequency key; ARGV[1] maximum; ARGV[2] ttl seconds
local current = tonumber(redis.call('GET', KEYS[1]) or '0')
if current >= tonumber(ARGV[1]) then return {0, current} end
local next = redis.call('INCR', KEYS[1])
if next == 1 then redis.call('EXPIRE', KEYS[1], tonumber(ARGV[2])) end
return {1, next}
