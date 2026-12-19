package session

import (
	"context"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

// MemberStore keeps one expiring Redis key per device. Membership in the
// per-user index is also mandatory: eviction of the index fails closed.
type MemberStore struct {
	client *redis.Client
	prefix string
}

func NewMemberStore(c *redis.Client, prefix string) *MemberStore { return &MemberStore{c, prefix} }
func (s *MemberStore) base(uid uint64) string {
	return s.prefix + "session:" + strconv.FormatUint(uid, 10) + ":"
}
func (s *MemberStore) keys(uid uint64, id string) []string {
	return []string{s.base(uid) + id, s.prefix + "sessions:" + strconv.FormatUint(uid, 10)}
}
func (s *MemberStore) run(ctx context.Context, script *redis.Script, keys []string, args ...any) (int64, error) {
	if s == nil || s.client == nil {
		return 0, ErrUnavailable
	}
	return script.Run(ctx, s.client, keys, args...).Int64()
}

var memberPut = redis.NewScript(`
local tm=redis.call('TIME')
local now=tm[1]*1000+math.floor(tm[2]/1000)
local ttl=tonumber(ARGV[3])
redis.call('ZREMRANGEBYSCORE',KEYS[2],'-inf',now)
if redis.call('EXISTS',KEYS[1])==1 then return 0 end
redis.call('PSETEX',KEYS[1],ttl,ARGV[2])
redis.call('ZADD',KEYS[2],now+ttl,ARGV[1])
local expiry=redis.call('ZREVRANGE',KEYS[2],0,0,'WITHSCORES')
redis.call('PEXPIREAT',KEYS[2],tonumber(expiry[2]))
return 1
`)
var memberExists = redis.NewScript(`
local value=redis.call('GET',KEYS[1])
local score=redis.call('ZSCORE',KEYS[2],ARGV[1])
local tm=redis.call('TIME')
local now=tm[1]*1000+math.floor(tm[2]/1000)
if not value or not score or tonumber(score)<=now then return 0 end
return 1
`)
var memberRotate = redis.NewScript(`
local value=redis.call('GET',KEYS[1])
local score=redis.call('ZSCORE',KEYS[2],ARGV[1])
local tm=redis.call('TIME')
local now=tm[1]*1000+math.floor(tm[2]/1000)
if not value or not score or tonumber(score)<=now then return 0 end
if value~=ARGV[2] then
 redis.call('DEL',KEYS[1]); redis.call('ZREM',KEYS[2],ARGV[1]); return -1
end
local ttl=tonumber(ARGV[4])
redis.call('PSETEX',KEYS[1],ttl,ARGV[3])
redis.call('ZREMRANGEBYSCORE',KEYS[2],'-inf',now)
redis.call('ZADD',KEYS[2],now+ttl,ARGV[1])
local expiry=redis.call('ZREVRANGE',KEYS[2],0,0,'WITHSCORES')
redis.call('PEXPIREAT',KEYS[2],tonumber(expiry[2]))
return 1
`)
var memberDelete = redis.NewScript(`
redis.call('DEL',KEYS[1]); redis.call('ZREM',KEYS[2],ARGV[1]); return 1
`)
var memberDeleteAll = redis.NewScript(`
local ids=redis.call('ZRANGE',KEYS[1],0,-1)
for _,id in ipairs(ids) do redis.call('DEL',ARGV[1]..id) end
redis.call('DEL',KEYS[1]); return 1
`)
var memberRate = redis.NewScript(`
local n=redis.call('INCR',KEYS[1])
if n==1 then redis.call('PEXPIRE',KEYS[1],ARGV[1]) end
return n
`)

func (s *MemberStore) Put(ctx context.Context, uid uint64, id, hash string, ttl time.Duration) (bool, error) {
	if ttl.Milliseconds() < 1 {
		return false, ErrUnavailable
	}
	n, e := s.run(ctx, memberPut, s.keys(uid, id), id, hash, ttl.Milliseconds())
	return n == 1, e
}
func (s *MemberStore) Exists(ctx context.Context, uid uint64, id string) (bool, error) {
	n, e := s.run(ctx, memberExists, s.keys(uid, id), id)
	return n == 1, e
}
func (s *MemberStore) Rotate(ctx context.Context, uid uint64, id, oldHash, newHash string, ttl time.Duration) (bool, error) {
	if ttl.Milliseconds() < 1 {
		return false, ErrUnavailable
	}
	n, e := s.run(ctx, memberRotate, s.keys(uid, id), id, oldHash, newHash, ttl.Milliseconds())
	return n == 1, e
}
func (s *MemberStore) Delete(ctx context.Context, uid uint64, id string) error {
	_, e := s.run(ctx, memberDelete, s.keys(uid, id), id)
	return e
}
func (s *MemberStore) DeleteAll(ctx context.Context, uid uint64) error {
	_, e := s.run(ctx, memberDeleteAll, []string{s.keys(uid, "")[1]}, s.base(uid))
	return e
}
func (s *MemberStore) AllowLogin(ctx context.Context, scope string, limit int, window time.Duration) (bool, error) {
	n, e := s.run(ctx, memberRate, []string{s.prefix + "login-rate:" + scope}, window.Milliseconds())
	return n <= int64(limit), e
}
