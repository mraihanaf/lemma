---------------------------- MODULE CacheAside ----------------------------
(* Read-through cache (redis.Cache.GetOrLoad) racing with writes
   (todo.Service.Update + Cache.Invalidate) on one key.
   Mode = "Naive":      a fill always stores what it loaded (the original cache-aside code).
   Mode = "Generation": a fill stores only if no Invalidate happened since the miss. *)
EXTENDS Naturals

CONSTANTS Mode, Readers, MaxWrites

VARIABLES db, cache, gen, rpc, rgen, rval, writes, wpc

vars == <<db, cache, gen, rpc, rgen, rval, writes, wpc>>

None == 0

Init ==
  /\ db = 1
  /\ cache = None
  /\ gen = 0
  /\ rpc = [r \in Readers |-> "get"]
  /\ rgen = [r \in Readers |-> 0]
  /\ rval = [r \in Readers |-> None]
  /\ writes = 0
  /\ wpc = "write"

\* Cache lookup: a hit ends the read, a miss records the generation.
Get(r) ==
  /\ rpc[r] = "get"
  /\ IF cache # None
       THEN rpc' = [rpc EXCEPT ![r] = "done"] /\ UNCHANGED rgen
       ELSE rpc' = [rpc EXCEPT ![r] = "load"] /\ rgen' = [rgen EXCEPT ![r] = gen]
  /\ UNCHANGED <<db, cache, gen, rval, writes, wpc>>

Load(r) ==
  /\ rpc[r] = "load"
  /\ rval' = [rval EXCEPT ![r] = db]
  /\ rpc' = [rpc EXCEPT ![r] = "fill"]
  /\ UNCHANGED <<db, cache, gen, rgen, writes, wpc>>

Fill(r) ==
  /\ rpc[r] = "fill"
  /\ IF Mode = "Naive" \/ gen = rgen[r] THEN cache' = rval[r] ELSE UNCHANGED cache
  /\ rpc' = [rpc EXCEPT ![r] = "done"]
  /\ UNCHANGED <<db, gen, rgen, rval, writes, wpc>>

Write ==
  /\ wpc = "write" /\ writes < MaxWrites
  /\ db' = db + 1
  /\ writes' = writes + 1
  /\ wpc' = "invalidate"
  /\ UNCHANGED <<cache, gen, rpc, rgen, rval>>

Invalidate ==
  /\ wpc = "invalidate"
  /\ cache' = None
  /\ gen' = gen + 1
  /\ wpc' = "write"
  /\ UNCHANGED <<db, rpc, rgen, rval, writes>>

Next == Write \/ Invalidate \/ \E r \in Readers : Get(r) \/ Load(r) \/ Fill(r)

Spec == Init /\ [][Next]_vars

Quiescent == wpc = "write" /\ \A r \in Readers : rpc[r] = "done"

\* Once every write is invalidated and every read finished, the cache is empty or current.
NoStaleCache == Quiescent => cache \in {None, db}
=============================================================================
