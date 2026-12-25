# Proposal: nest

Separate the server's own host daemon (`duq nest`, `duq-nest.service`, `internal/nest`) from paired client device nodes (`duq-node`, `internal/nodes`), so `nodes` holds only real user devices (laptop, phone, smart speakers) while `nest` owns host-side actions on the server Duq runs on (starting with `SwitchEngine` and `duq-nest.service`).
