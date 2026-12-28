-- What the nodes behind one internet address may send to the platform together, over this edge (nodes-47).
alter table na_private_edge
    add column upload_mbit  integer check (upload_mbit > 0), -- null: no limit
    add column upload_until timestamptz;                     -- null: until somebody changes it
