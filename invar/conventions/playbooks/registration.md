# Single-version API and Manager

Choose a dedicated entry per group and version. Register external types on both schemes. Server storage also needs the internal version. Supply explicit resource names, validation and main/status isolation. Start the Manager inside OnReady with the client scheme after API readiness. Register every controller once, avoid writes when observed state already matches, retry conflicts and ignore NotFound. Propagate errors and cancellation and wait for Manager and storage shutdown.

Use one cluster-scoped group and scalar fields initially. Review deep copies, identity, encoding, scope and storage prefix before deploying. Standalone managers need only a client configuration, their own scheme and controllers. They can use an existing cluster without a private API or storage.

Use a lower-case DNS label such as edge-jobs for group. The group label is preserved in the API name and default storage prefix. Pass the exact exported Kind, including acronym casing such as HTTPRoute. Group, GV, AddToScheme, StorageConfig, ManagerOptions, Run and Main collide with generated declarations or Go test entrypoints. Keep one Kind per normalized file stem and review pluralization before writing data.

When migrating from 1.0.0, check any previously flattened group labels and normalized Kind names against the live API and storage keys. Preserve existing wire identities until an explicit migration has been tested. A changed contract import requires a reviewed edit to the protected test file.
