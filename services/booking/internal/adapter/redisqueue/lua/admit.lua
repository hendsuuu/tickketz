-- KEYS: 1 antrean, 2 aktif, 3 terakhir terlihat, 4 daftar konser
-- ARGV: 1 now_ms, 2 kapasitas, 3 lama_sesi_ms, 4 batas_hilang_ms, 5 event_id, 6 umur kunci (ms)
redis.call('ZREMRANGEBYSCORE', KEYS[2], '-inf', ARGV[1])
local now = tonumber(ARGV[1])
local free = tonumber(ARGV[2]) - redis.call('ZCARD', KEYS[2])
local admitted = {}
while #admitted < free do
  local popped = redis.call('ZPOPMIN', KEYS[1])
  if #popped == 0 then break end
  local user = popped[1]
  local seen = redis.call('ZSCORE', KEYS[3], user)
  redis.call('ZREM', KEYS[3], user)
  -- Orang yang sudah menutup halaman dilewati supaya tidak menahan giliran.
  if seen and tonumber(seen) >= now - tonumber(ARGV[4]) then
    redis.call('ZADD', KEYS[2], now + tonumber(ARGV[3]), user)
    admitted[#admitted + 1] = user
  end
end
if #admitted > 0 then redis.call('PEXPIRE', KEYS[2], ARGV[6]) end
if redis.call('ZCARD', KEYS[1]) == 0 and redis.call('ZCARD', KEYS[2]) == 0 then
  redis.call('SREM', KEYS[4], ARGV[5])
end
return admitted
