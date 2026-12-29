# Single-version API and Manager

Choose a dedicated entry per group and version. Register external types on both schemes. Server storage also needs the internal version. Supply explicit resource names, validation and main/status isolation. Start the Manager inside OnReady with the client scheme after API readiness. Register every controller once, avoid writes when observed state already matches, retry conflicts and ignore NotFound. Propagate errors and cancellation and wait for Manager and storage shutdown.

Use one cluster-scoped group and scalar fields initially. Review deep copies, identity, encoding, scope and storage prefix before deploying. Standalone managers need only a client configuration, their own scheme and controllers. They can use an existing cluster without a private API or storage.
