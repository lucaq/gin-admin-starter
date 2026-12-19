import type { PermissionNode, PermissionTreeNode } from '@/types/rbac'

export function getDescendantIds<T extends { id: number; parentId: number }>(
  nodes: T[],
  nodeId: number,
): number[] {
  const result: number[] = []
  const visit = (parentId: number) => {
    nodes
      .filter((node) => node.parentId === parentId)
      .forEach((node) => {
        result.push(node.id)
        visit(node.id)
      })
  }
  visit(nodeId)
  return result
}

export function getAncestorIds<T extends { id: number; parentId: number }>(
  nodes: T[],
  nodeId: number,
): number[] {
  const result: number[] = []
  let current = nodes.find((node) => node.id === nodeId)
  while (current?.parentId) {
    result.push(current.parentId)
    current = nodes.find((node) => node.id === current?.parentId)
  }
  return result
}

export function togglePermissionBranch(
  selectedIds: number[],
  nodes: PermissionNode[],
  nodeId: number,
  checked: boolean,
) {
  const selected = new Set(selectedIds)
  const descendants = getDescendantIds(nodes, nodeId)

  if (checked) {
    selected.add(nodeId)
    descendants.forEach((id) => selected.add(id))
    getAncestorIds(nodes, nodeId).forEach((id) => selected.add(id))
  } else {
    selected.delete(nodeId)
    descendants.forEach((id) => selected.delete(id))
  }

  return [...selected]
}

export function buildPermissionTree(
  nodes: PermissionNode[],
  includeDisabled = false,
): PermissionTreeNode[] {
  const byParent = new Map<number, PermissionTreeNode[]>()
  nodes
    .filter((node) => includeDisabled || node.enabled)
    .sort((a, b) => a.sort - b.sort || a.id - b.id)
    .forEach((node) => {
      const group = byParent.get(node.parentId) ?? []
      group.push({ ...node })
      byParent.set(node.parentId, group)
    })

  const attach = (parentId: number): PermissionTreeNode[] =>
    (byParent.get(parentId) ?? []).map((node) => {
      const children = attach(node.id)
      return children.length ? { ...node, children } : node
    })

  return attach(0)
}
