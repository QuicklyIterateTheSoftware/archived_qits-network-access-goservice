-- A device's entry here can end because the device moved to the network of the nodes, with its id and
-- key (qits-5348). Nobody removed it then, and qits-idp keeps it signed in.
alter table na_peer drop constraint na_peer_revoke_reason_check;
alter table na_peer add constraint na_peer_revoke_reason_check
    check (revoke_reason in ('REVOKED', 'USER_DELETED', 'NODE_DELETED', 'REPLACED', 'MOVED'));
