-- KEYS: 1 antrean, 2 aktif, 3 nomor urut, 4 terakhir terlihat, 5 daftar konser
-- ARGV: 1 user_id, 2 now_ms, 3 event_id, 4 umur kunci (ms)
local exp = redis.call('ZSCORE', KEYS[2], ARGV[1])
if exp and tonumber(exp) > tonumber(ARGV[2]) then
  return {tonumber(exp), 0}
end
redis.call('ZADD', KEYS[4], ARGV[2], ARGV[1])
if not redis.call('ZSCORE', KEYS[1], ARGV[1]) then
  redis.call('ZADD', KEYS[1], redis.call('INCR', KEYS[3]), ARGV[1])
  redis.call('SADD', KEYS[5], ARGV[3])
end
for i = 1, 4 do redis.call('PEXPIRE', KEYS[i], ARGV[4]) end
return {0, redis.call('ZRANK', KEYS[1], ARGV[1]) + 1}
