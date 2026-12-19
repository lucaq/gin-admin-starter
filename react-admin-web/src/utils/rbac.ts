import { permissionTitle } from "@/i18n";
import type { PermissionNode, PermissionTreeNode } from "@/types/rbac";

export function buildTree<T extends { id: number; parentId: number }>(
  items: T[],
  parentId = 0,
): Array<T & { children?: T[] }> {
  return items
    .filter((item) => item.parentId === parentId)
    .map((item) => {
      const children = buildTree(items, item.id);
      return children.length ? { ...item, children } : item;
    });
}

export function flattenTree<T extends { children?: T[] }>(nodes: T[]): T[] {
  return nodes.flatMap((node) => [node, ...flattenTree(node.children || [])]);
}

export function buildPermissionTree(
  nodes: PermissionNode[],
  includeDisabled = false,
) {
  const sorted = nodes
    .filter((node) => includeDisabled || node.enabled)
    .sort((a, b) => a.sort - b.sort || a.id - b.id);
  return buildTree(sorted) as PermissionTreeNode[];
}

export function permissionTreeData(nodes: PermissionTreeNode[]): Array<{
  key: number;
  title: string;
  children?: ReturnType<typeof permissionTreeData>;
}> {
  return nodes.map((node) => ({
    key: node.id,
    title: permissionTitle(node),
    children: node.children?.length
      ? permissionTreeData(node.children)
      : undefined,
  }));
}
