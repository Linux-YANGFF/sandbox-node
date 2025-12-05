package pb

// Placeholder proto types for compilation in absence of real proto

type RegisterNodeRequest struct{
    NodeId string
}

type RegisterNodeResponse struct{
    Status string
}

type HeartbeatRequest struct{
    NodeId string
}

type HeartbeatResponse struct{
    Alive bool
}

