-- KEYS[1] quota key; ARGV[1] limit; ARGV[2] requested units; ARGV[3] ttl seconds
local current = tonumber(redis.call('GET', KEYS[1]) or '0')
local limit = tonumber(ARGV[1])
local units = tonumber(ARGV[2])
if current + units > limit then
  return {0, current}
end
local next = redis.call('INCRBY', KEYS[1], units)
if next == units then redis.call('EXPIRE', KEYS[1], tonumber(ARGV[3])) end
return {1, next}
