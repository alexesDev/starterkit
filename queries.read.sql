-- name: DBGetUserByID :one
select * from users where id = ?;

-- name: DBGetUserBan :one
select * from user_bans where user_id = ?;

-- name: DBGetAdminByUserID :one
select * from admins where user_id = ?;

-- name: DBGetIdentityByOIDC :one
select u.id,
       u.email,
       u.name,
       u.created_at,
       u.last_signin_at,
       case when a.user_id is null then 0 else 1 end as is_admin,
       coalesce(b.reason, '') as ban_reason
  from users u
  left join admins a on a.user_id = u.id
  left join user_bans b on b.user_id = u.id
 where u.oidc_issuer = ? and u.oidc_subject = ?;

-- name: DBListUsers :many
select u.id,
       u.email,
       u.name,
       u.created_at,
       u.last_signin_at,
       case when a.user_id is null then 0 else 1 end as is_admin,
       coalesce(b.reason, '') as ban_reason
  from users u
  left join admins a on a.user_id = u.id
  left join user_bans b on b.user_id = u.id
 where u.id < sqlc.arg(before)
 order by u.id desc
 limit sqlc.arg(page_limit);

-- name: DBGetAdminUserByID :one
select u.id,
       u.email,
       u.name,
       u.created_at,
       u.last_signin_at,
       case when a.user_id is null then 0 else 1 end as is_admin,
       coalesce(b.reason, '') as ban_reason
  from users u
  left join admins a on a.user_id = u.id
  left join user_bans b on b.user_id = u.id
 where u.id = ?;

-- name: DBCountUsers :one
select count(*) from users;

-- name: DBListAdmins :many
select a.user_id, a.created_at, u.email, u.name
  from admins a
  join users u on u.id = a.user_id
 where a.user_id < sqlc.arg(before)
 order by a.user_id desc
 limit sqlc.arg(page_limit);

-- name: DBCountAdmins :one
select count(*) from admins;

-- name: DBListAuditLog :many
select * from audit_log
 where id < sqlc.arg(before)
 order by id desc
 limit sqlc.arg(page_limit);

-- name: DBCountAuditLog :one
select count(*) from audit_log;

-- name: DBListQueuedJobs :many
select id, body from goqite where queue = ?;

-- name: DBCountQueuedJobs :one
select count(*) from goqite where queue = ?;

-- name: DBCountExhaustedJobs :one
select count(*) from goqite where queue = @queue and received >= @max_receive;

-- name: DBListJobMessages :many
select id, queue, body, created, updated, timeout, received
  from goqite
 order by created desc
 limit ?;

-- name: DBCountJobMessages :one
select count(*) from goqite;

-- name: DBListMCPKeys :many
select k.id, k.name, k.created_at, k.last_used_at, k.revoked_at, k.user_id, u.email as owner_email
  from mcp_keys k
  join users u on u.id = k.user_id
 where k.id < sqlc.arg(before)
 order by k.id desc
 limit sqlc.arg(page_limit);

-- name: DBCountMCPKeys :one
select count(*) from mcp_keys;

-- name: DBGetMCPKeyByID :one
select k.id, k.name, k.created_at, k.last_used_at, k.revoked_at, k.user_id, u.email as owner_email
  from mcp_keys k
  join users u on u.id = k.user_id
 where k.id = ?;

-- name: DBGetMCPKeyIdentityByHash :one
select k.id as key_id,
       k.revoked_at,
       u.id,
       u.email,
       u.name,
       u.created_at,
       case when a.user_id is null then 0 else 1 end as is_admin,
       coalesce(b.reason, '') as ban_reason
  from mcp_keys k
  join users u on u.id = k.user_id
  left join admins a on a.user_id = u.id
  left join user_bans b on b.user_id = u.id
 where k.key_hash = ?;

-- name: DBGetLastJobRun :one
select * from job_runs where job = ? order by id desc limit 1;

-- name: DBListJobRuns :many
select * from job_runs order by id desc limit ?;

-- name: DBCountJobRuns :one
select count(*) from job_runs;
