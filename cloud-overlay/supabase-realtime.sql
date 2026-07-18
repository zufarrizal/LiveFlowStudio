-- Run this in Supabase SQL Editor only after Anonymous Sign-Ins are enabled.
-- Overlay viewers may receive private broadcasts, but cannot publish them.
-- The future server-side publisher uses a privileged server secret that is
-- never embedded in this website or in the desktop executable.

alter table realtime.messages enable row level security;

drop policy if exists "anonymous overlay viewers can receive" on realtime.messages;
create policy "anonymous overlay viewers can receive"
on realtime.messages
for select
to authenticated
using (
  coalesce((auth.jwt() ->> 'is_anonymous')::boolean, false)
  and realtime.topic() ~ '^overlay:[a-z0-9._]{2,24}:screen:[1-8]$'
);
