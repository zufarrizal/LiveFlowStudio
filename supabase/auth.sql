-- LiveFlow Studio account authorization.
-- Re-run this entire file in Supabase SQL Editor after every authorization update.
-- Supabase Auth keeps credentials in auth.users. LiveFlow uses exactly one
-- application table, public.liveflow_accounts, for authorization and TikTok mapping.

create extension if not exists pgcrypto with schema extensions;

create table if not exists public.liveflow_accounts (
  user_id uuid primary key references auth.users(id) on delete cascade,
  tiktok_username text not null unique,
  active boolean not null default true,
  expires_at timestamptz,
  device_token_hash text,
  ip_address_hash text,
  revoked_device_token_hashes text[] not null default '{}'::text[],
  device_bound_at timestamptz,
  created_at timestamptz not null default now(),
  updated_at timestamptz not null default now(),
  constraint liveflow_accounts_username_format
    check (tiktok_username = lower(tiktok_username) and tiktok_username ~ '^[a-z0-9._]{2,24}$'),
  constraint liveflow_accounts_device_hash_format
    check (device_token_hash is null or device_token_hash ~ '^[0-9a-f]{64}$'),
  constraint liveflow_accounts_ip_hash_format
    check (ip_address_hash is null or ip_address_hash ~ '^[0-9a-f]{64}$'),
  constraint liveflow_accounts_device_ip_pair
    check ((device_token_hash is null) = (ip_address_hash is null))
);

-- Compatibility with installations created before trial accounts existed.
-- This statement must run before any function or migration reads expires_at.
alter table public.liveflow_accounts
  add column if not exists expires_at timestamptz,
  add column if not exists device_token_hash text,
  add column if not exists ip_address_hash text,
  add column if not exists revoked_device_token_hashes text[] not null default '{}'::text[],
  add column if not exists device_bound_at timestamptz;

-- Recover safely from any interrupted pre-release migration that wrote only
-- one half of the pair. A complete binding is always claimed atomically below.
update public.liveflow_accounts
set device_token_hash = null,
    ip_address_hash = null,
    device_bound_at = null,
    updated_at = now()
where (device_token_hash is null) <> (ip_address_hash is null);

do $constraint$
begin
  if not exists (
    select 1
    from pg_catalog.pg_constraint
    where conname = 'liveflow_accounts_device_hash_format'
      and conrelid = 'public.liveflow_accounts'::regclass
  ) then
    alter table public.liveflow_accounts
      add constraint liveflow_accounts_device_hash_format
      check (device_token_hash is null or device_token_hash ~ '^[0-9a-f]{64}$');
  end if;
end
$constraint$;

do $constraint$
begin
  if not exists (
    select 1
    from pg_catalog.pg_constraint
    where conname = 'liveflow_accounts_device_ip_pair'
      and conrelid = 'public.liveflow_accounts'::regclass
  ) then
    alter table public.liveflow_accounts
      add constraint liveflow_accounts_device_ip_pair
      check ((device_token_hash is null) = (ip_address_hash is null));
  end if;
end
$constraint$;

do $constraint$
begin
  if not exists (
    select 1
    from pg_catalog.pg_constraint
    where conname = 'liveflow_accounts_ip_hash_format'
      and conrelid = 'public.liveflow_accounts'::regclass
  ) then
    alter table public.liveflow_accounts
      add constraint liveflow_accounts_ip_hash_format
      check (ip_address_hash is null or ip_address_hash ~ '^[0-9a-f]{64}$');
  end if;
end
$constraint$;

-- One-time migration from the former two-table design. Dynamic SQL keeps this
-- script re-runnable after allowed_tiktok_users has already been removed.
do $migration$
begin
  if to_regclass('public.allowed_tiktok_users') is not null then
    execute $sql$
      update public.liveflow_accounts as account
      set active = account.active and allowed.enabled,
          expires_at = coalesce(account.expires_at, allowed.expires_at),
          updated_at = now()
      from public.allowed_tiktok_users as allowed
      where account.tiktok_username = allowed.normalized_username
    $sql$;
  end if;
end
$migration$;

alter table public.liveflow_accounts enable row level security;

-- Authenticated clients receive read-only access to their own non-secret account
-- assignment. Admin operations use a Supabase secret/service-role key server-side.
revoke all on public.liveflow_accounts from anon, authenticated;
grant select (user_id, tiktok_username, active, expires_at)
on public.liveflow_accounts
to authenticated;

drop policy if exists "Users can read their own LiveFlow account" on public.liveflow_accounts;
drop policy if exists "Deny direct client access" on public.liveflow_accounts;

-- RLS limits the read-only grant above to the signed-in user's stable owner ID.
-- No INSERT, UPDATE, or DELETE grant/policy is provided to client roles.
create policy "Users can read their own LiveFlow account"
on public.liveflow_accounts
for select
to authenticated
using ((select auth.uid()) = user_id);

-- The first valid desktop login claims the account for one locally generated
-- device token. Repeated calls from that device are idempotent; another device
-- cannot replace the binding. Only the owner-side Admin app may reset it.
create or replace function public.claim_my_liveflow_device(p_device_token text, p_ip_address text)
returns boolean
language plpgsql
volatile
security definer
set search_path = ''
as $$
declare
  claimed boolean := false;
  supplied_hash text;
  supplied_ip_hash text;
begin
  if auth.uid() is null or p_device_token is null or p_device_token !~ '^[A-Za-z0-9_-]{43}$' then
    return false;
  end if;

  begin
    p_ip_address := pg_catalog.host(p_ip_address::pg_catalog.inet);
  exception when invalid_text_representation then
    return false;
  end;

  supplied_hash := pg_catalog.encode(extensions.digest(p_device_token, 'sha256'), 'hex');
  supplied_ip_hash := pg_catalog.encode(extensions.digest(p_device_token || ':' || p_ip_address, 'sha256'), 'hex');
  update public.liveflow_accounts as account
  set device_token_hash = supplied_hash,
      ip_address_hash = supplied_ip_hash,
      device_bound_at = coalesce(account.device_bound_at, now()),
      updated_at = case when account.device_token_hash is null then now() else account.updated_at end
  where account.user_id = auth.uid()
    and account.active = true
    and (account.expires_at is null or account.expires_at > now())
    and (
      (
        account.device_token_hash is null
        and account.ip_address_hash is null
        and not (supplied_hash = any(account.revoked_device_token_hashes))
      )
      or (account.device_token_hash = supplied_hash and account.ip_address_hash = supplied_ip_hash)
    )
  returning true into claimed;

  return coalesce(claimed, false);
end;
$$;

revoke all on function public.claim_my_liveflow_device(text, text) from public, anon;
grant execute on function public.claim_my_liveflow_device(text, text) to authenticated;

-- Reset is an owner-only operation. It atomically revokes the previous device
-- token before clearing the active device + IP pair, so an already-running old
-- desktop cannot race the replacement device and claim the account again.
create or replace function public.reset_liveflow_device(p_user_id uuid)
returns boolean
language plpgsql
volatile
security invoker
set search_path = ''
as $$
declare
  reset_succeeded boolean := false;
begin
  update public.liveflow_accounts as account
  set revoked_device_token_hashes = case
        when account.device_token_hash is null then account.revoked_device_token_hashes
        else pg_catalog.array_append(
          pg_catalog.array_remove(account.revoked_device_token_hashes, account.device_token_hash),
          account.device_token_hash
        )
      end,
      device_token_hash = null,
      ip_address_hash = null,
      device_bound_at = null,
      updated_at = now()
  where account.user_id = p_user_id
  returning true into reset_succeeded;

  return coalesce(reset_succeeded, false);
end;
$$;

revoke all on function public.reset_liveflow_device(uuid) from public, anon, authenticated;
grant execute on function public.reset_liveflow_device(uuid) to service_role;

-- Keep the established RPC name for the Worker, but require the bound device
-- token. Calls from an old client that omit the defaulted argument return null.
drop function if exists public.get_my_tiktok_username();
drop function if exists public.get_my_tiktok_username(text);
create or replace function public.get_my_tiktok_username(p_device_token text default null, p_ip_address text default null)
returns text
language sql
stable
security definer
set search_path = ''
as $$
  select account.tiktok_username
  from public.liveflow_accounts as account
  where account.user_id = auth.uid()
    and account.active = true
    and (account.expires_at is null or account.expires_at > now())
    and p_device_token ~ '^[A-Za-z0-9_-]{43}$'
    and p_ip_address is not null
    and account.device_token_hash = pg_catalog.encode(extensions.digest(p_device_token, 'sha256'), 'hex')
    and account.ip_address_hash = pg_catalog.encode(extensions.digest(p_device_token || ':' || pg_catalog.host(p_ip_address::pg_catalog.inet), 'sha256'), 'hex')
  limit 1;
$$;

revoke all on function public.get_my_tiktok_username(text, text) from public, anon;
grant execute on function public.get_my_tiktok_username(text, text) to authenticated;

-- Active users may change only their own current username and only from the
-- bound device. The unique table constraint keeps one username assigned to at
-- most one email at a time.
drop function if exists public.update_my_tiktok_username(text, text, text);
create function public.update_my_tiktok_username(p_tiktok_username text, p_device_token text, p_ip_address text)
returns jsonb
language plpgsql
volatile
security definer
set search_path = ''
as $$
declare
  normalized_username text := lower(trim(leading '@' from trim(p_tiktok_username)));
  supplied_hash text;
  supplied_ip_hash text;
  updated_account public.liveflow_accounts%rowtype;
begin
  if auth.uid() is null then
    raise exception using errcode = '42501', message = 'Authentication is required.';
  end if;
  if normalized_username !~ '^[a-z0-9._]{2,24}$' then
    raise exception using errcode = '22023', message = 'TikTok username must contain 2-24 letters, numbers, dots, or underscores.';
  end if;
  if p_device_token is null or p_device_token !~ '^[A-Za-z0-9_-]{43}$' then
    raise exception using errcode = '42501', message = 'This device identity is invalid.';
  end if;

  begin
    p_ip_address := pg_catalog.host(p_ip_address::pg_catalog.inet);
  exception when invalid_text_representation then
    raise exception using errcode = '42501', message = 'This network identity is invalid.';
  end;

  supplied_hash := pg_catalog.encode(extensions.digest(p_device_token, 'sha256'), 'hex');
  supplied_ip_hash := pg_catalog.encode(extensions.digest(p_device_token || ':' || p_ip_address, 'sha256'), 'hex');
  update public.liveflow_accounts as account
  set tiktok_username = normalized_username,
      updated_at = now()
  where account.user_id = auth.uid()
    and account.active = true
    and (account.expires_at is null or account.expires_at > now())
    and account.device_token_hash = supplied_hash
    and account.ip_address_hash = supplied_ip_hash
  returning account.* into updated_account;

  if updated_account.user_id is null then
    raise exception using errcode = '42501', message = 'This account is inactive, expired, or linked to another device.';
  end if;
  return jsonb_build_object(
    'tiktok_username', updated_account.tiktok_username,
    'active', updated_account.active,
    'expires_at', updated_account.expires_at,
    'expired', updated_account.expires_at is not null and updated_account.expires_at <= now(),
    'device_bound', updated_account.device_token_hash is not null
  );
exception
  when unique_violation then
    raise exception using errcode = '23505', message = 'This TikTok username is already linked to another account.';
end;
$$;

revoke all on function public.update_my_tiktok_username(text, text, text) from public, anon;
grant execute on function public.update_my_tiktok_username(text, text, text) to authenticated;

-- Detailed status used by the desktop login page. The username-only RPC stays
-- available for Cloudflare Worker and other authorization consumers.
create or replace function public.get_my_liveflow_access()
returns jsonb
language sql
stable
security definer
set search_path = ''
as $$
  select jsonb_build_object(
    'tiktok_username', account.tiktok_username,
    'active', account.active,
    'expires_at', account.expires_at,
    'expired', account.expires_at is not null and account.expires_at <= now(),
    'device_bound', account.device_token_hash is not null
  )
  from public.liveflow_accounts as account
  where account.user_id = auth.uid()
  limit 1;
$$;

revoke all on function public.get_my_liveflow_access() from public, anon;
grant execute on function public.get_my_liveflow_access() to authenticated;

-- Remove the obsolete username allowlist RPC from the former two-table design.
-- No current application or Worker calls this function.
drop function if exists public.is_tiktok_username_allowed(text);

-- rls_auto_enable may be attached to a database event trigger. Keep the helper
-- intact, but prevent it from being invoked through the public Data API.
do $cleanup$
begin
  if to_regprocedure('public.rls_auto_enable()') is not null then
    execute 'revoke all on function public.rls_auto_enable() from public, anon, authenticated';
  end if;
end
$cleanup$;

-- Current RPCs no longer depend on the former table, so it can now be removed
-- without CASCADE and without dropping account functions.
drop table if exists public.allowed_tiktok_users;

-- Example: authorize an existing Supabase Auth user permanently.
-- insert into public.liveflow_accounts (user_id, tiktok_username, active, expires_at)
-- select id, 'buyer_tiktok_username', true, null
-- from auth.users
-- where email = 'buyer@example.com'
-- on conflict (user_id) do update
-- set tiktok_username = excluded.tiktok_username,
--     active = excluded.active,
--     expires_at = excluded.expires_at,
--     updated_at = now();
--
-- For a trial, replace null above with: now() + interval '7 days'
-- To allow a legitimate device replacement, use LiveFlow Admin's Reset device
-- action. The equivalent owner-only SQL is:
-- select public.reset_liveflow_device('<auth-user-uuid>'::uuid);
