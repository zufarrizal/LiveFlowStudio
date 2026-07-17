# Security policy

LiveFlow Studio is maintained in a private repository. Do not place customer data, TikTok cookies, Supabase `service_role` keys, database passwords, signing certificates, private keys, or production credentials in GitHub issues, pull requests, Actions logs, or commits.

Report security issues privately to `masjuple96@gmail.com`. Include the affected version, reproduction steps, and impact. Do not publish the issue before a fix is available.

The Supabase publishable key used by the desktop application is not a privileged secret. Database access must still be restricted by RLS and narrowly scoped RPC permissions. Signing certificates and service-role credentials must remain outside the repository and GitHub Actions unless stored as encrypted repository secrets for a reviewed signing workflow.

