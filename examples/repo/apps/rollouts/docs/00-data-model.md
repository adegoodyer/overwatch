# Data Model
What rollouts stores and the states a deployment goes through.

## Entities
| Entity | What it is | Identified by |
| ------ | ---------- | ------------- |
| **cluster** | somewhere apps are deployed | its name |
| **deployment** | one version of an app sent to one cluster | itself |

A cluster has many deployments. Deleting a cluster is refused while one of them is running.

## States
| From | To | Caused by |
| ---- | -- | --------- |
| (new) | `running` | the pipeline starts it |
| `running` | `done` | every pod is ready |
| `running` | `stuck` | nothing has changed for 10 minutes |
| `stuck` | `running` | a pod becomes ready |

A deployment that is `done` never changes. Deploying again makes a new one.
