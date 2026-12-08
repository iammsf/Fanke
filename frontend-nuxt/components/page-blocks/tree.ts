import { createBlock, newBlockId, type PageBlock } from './types'

export interface DropTarget {
  parentId: string | null
  slotIndex: number
  index: number
}

export function cloneNodeWithNewIds(node: PageBlock): PageBlock {
  const cloned: PageBlock = {
    id: newBlockId(),
    type: node.type,
    data: JSON.parse(JSON.stringify(node.data || {})),
    style: node.style ? JSON.parse(JSON.stringify(node.style)) : {},
  }
  if (Array.isArray(node.children)) {
    cloned.children = node.children.map((ch) => cloneNodeWithNewIds(ch))
  }
  if (Array.isArray(node.slots)) {
    cloned.slots = node.slots.map((col) => col.map((ch) => cloneNodeWithNewIds(ch)))
  }
  return cloned
}

export function findNodeById(blocks: PageBlock[], id: string | null | undefined): PageBlock | null {
  if (!id) return null
  for (const b of blocks) {
    if (b.id === id) return b
    if (Array.isArray(b.children)) {
      const hit = findNodeById(b.children, id)
      if (hit) return hit
    }
    if (Array.isArray(b.slots)) {
      for (const col of b.slots) {
        const hit = findNodeById(col, id)
        if (hit) return hit
      }
    }
  }
  return null
}

export function containsNodeId(root: PageBlock, targetId: string): boolean {
  if (root.id === targetId) return true
  if (Array.isArray(root.children) && root.children.some((ch) => containsNodeId(ch, targetId))) return true
  if (Array.isArray(root.slots)) {
    for (const col of root.slots) {
      if (col.some((ch) => containsNodeId(ch, targetId))) return true
    }
  }
  return false
}

export function countNodes(blocks: PageBlock[]): number {
  let n = 0
  for (const b of blocks) {
    n += 1
    if (Array.isArray(b.children)) n += countNodes(b.children)
    if (Array.isArray(b.slots)) {
      for (const col of b.slots) n += countNodes(col)
    }
  }
  return n
}

export function getDepthOfId(blocks: PageBlock[], id: string, depth = 1): number {
  for (const b of blocks) {
    if (b.id === id) return depth
    if (Array.isArray(b.children)) {
      const d = getDepthOfId(b.children, id, depth + 1)
      if (d > 0) return d
    }
    if (Array.isArray(b.slots)) {
      for (const col of b.slots) {
        const d = getDepthOfId(col, id, depth + 1)
        if (d > 0) return d
      }
    }
  }
  return 0
}

export function maxSubtreeDepth(node: PageBlock): number {
  let maxChild = 0
  if (Array.isArray(node.children)) {
    for (const ch of node.children) maxChild = Math.max(maxChild, maxSubtreeDepth(ch))
  }
  if (Array.isArray(node.slots)) {
    for (const col of node.slots) {
      for (const ch of col) maxChild = Math.max(maxChild, maxSubtreeDepth(ch))
    }
  }
  return 1 + maxChild
}

export function updateNodeById(blocks: PageBlock[], updated: PageBlock): PageBlock[] {
  return blocks.map((b) => {
    if (b.id === updated.id) return updated
    let next = b
    if (Array.isArray(b.children)) {
      const nextCh = updateNodeById(b.children, updated)
      if (nextCh !== b.children) next = { ...next, children: nextCh }
    }
    if (Array.isArray(b.slots)) {
      let changed = false
      const nextSlots = b.slots.map((col) => {
        const nextCol = updateNodeById(col, updated)
        if (nextCol !== col) changed = true
        return nextCol
      })
      if (changed) next = { ...next, slots: nextSlots }
    }
    return next
  })
}

export function removeNodeById(blocks: PageBlock[], id: string): { blocks: PageBlock[]; removed: PageBlock | null } {
  let removed: PageBlock | null = null
  const out: PageBlock[] = []
  for (const b of blocks) {
    if (b.id === id) {
      removed = b
      continue
    }
    let next = b
    if (Array.isArray(b.children) && !removed) {
      const res = removeNodeById(b.children, id)
      if (res.removed) {
        removed = res.removed
        next = { ...b, children: res.blocks }
      }
    }
    if (Array.isArray(b.slots) && !removed) {
      const nextSlots = b.slots.map((col) => {
        if (removed) return col
        const res = removeNodeById(col, id)
        if (res.removed) {
          removed = res.removed
          return res.blocks
        }
        return col
      })
      if (removed) next = { ...b, slots: nextSlots }
    }
    out.push(next)
  }
  return { blocks: out, removed }
}

export function insertNodeAtTarget(blocks: PageBlock[], target: DropTarget, node: PageBlock): PageBlock[] {
  if (target.parentId === null) {
    const next = [...blocks]
    const idx = Math.max(0, Math.min(next.length, target.index))
    next.splice(idx, 0, node)
    return next
  }
  return blocks.map((b) => {
    if (b.id === target.parentId) {
      if (b.type === 'container') {
        const list = [...(b.children || [])]
        const idx = Math.max(0, Math.min(list.length, target.index))
        list.splice(idx, 0, node)
        return { ...b, children: list }
      }
      if (b.type === 'columns') {
        const slots = (b.slots || [[], []]).map((c) => [...c])
        const sIdx = Math.max(0, Math.min(slots.length - 1, target.slotIndex))
        const idx = Math.max(0, Math.min(slots[sIdx].length, target.index))
        slots[sIdx].splice(idx, 0, node)
        return { ...b, slots }
      }
    }
    let next = b
    if (Array.isArray(b.children)) {
      const nextCh = insertNodeAtTarget(b.children, target, node)
      if (nextCh !== b.children) next = { ...next, children: nextCh }
    }
    if (Array.isArray(b.slots)) {
      const nextSlots = b.slots.map((col) => insertNodeAtTarget(col, target, node))
      if (nextSlots.some((c, i) => c !== b.slots![i])) next = { ...next, slots: nextSlots }
    }
    return next
  })
}

export function locateNode(blocks: PageBlock[], id: string, parentId: string | null = null, slotIndex = 0): DropTarget | null {
  for (let i = 0; i < blocks.length; i++) {
    const b = blocks[i]
    if (b.id === id) return { parentId, slotIndex, index: i }
    if (Array.isArray(b.children)) {
      const hit = locateNode(b.children, id, b.id, 0)
      if (hit) return hit
    }
    if (Array.isArray(b.slots)) {
      for (let s = 0; s < b.slots.length; s++) {
        const hit = locateNode(b.slots[s], id, b.id, s)
        if (hit) return hit
      }
    }
  }
  return null
}

export function moveNodeToTarget(blocks: PageBlock[], sourceId: string, target: DropTarget): PageBlock[] {
  const sourceNode = findNodeById(blocks, sourceId)
  if (!sourceNode) return blocks
  // Prevent dragging a container/columns into itself or any of its descendants
  if (target.parentId && containsNodeId(sourceNode, target.parentId)) return blocks
  // Check depth limit (max 4 levels matching backend)
  const parentDepth = target.parentId ? getDepthOfId(blocks, target.parentId) : 0
  if (parentDepth + maxSubtreeDepth(sourceNode) > 4) return blocks

  const srcLoc = locateNode(blocks, sourceId)
  let adjustedIndex = target.index
  if (srcLoc && srcLoc.parentId === target.parentId && srcLoc.slotIndex === target.slotIndex && srcLoc.index < target.index) {
    adjustedIndex -= 1
  }

  const { blocks: withoutSrc, removed } = removeNodeById(blocks, sourceId)
  if (!removed) return blocks
  return insertNodeAtTarget(withoutSrc, { ...target, index: adjustedIndex }, removed)
}

export function moveNodeSibling(blocks: PageBlock[], id: string, delta: -1 | 1): PageBlock[] {
  const idx = blocks.findIndex((b) => b.id === id)
  if (idx !== -1) {
    const target = idx + delta
    if (target < 0 || target >= blocks.length) return blocks
    const next = [...blocks]
    const [item] = next.splice(idx, 1)
    next.splice(target, 0, item)
    return next
  }
  return blocks.map((b) => {
    let next = b
    if (Array.isArray(b.children)) {
      const ch = moveNodeSibling(b.children, id, delta)
      if (ch !== b.children) next = { ...next, children: ch }
    }
    if (Array.isArray(b.slots)) {
      const slots = b.slots.map((col) => moveNodeSibling(col, id, delta))
      if (slots.some((c, i) => c !== b.slots![i])) next = { ...next, slots }
    }
    return next
  })
}

export function duplicateNodeById(blocks: PageBlock[], id: string): { blocks: PageBlock[]; clonedId: string | null } {
  const loc = locateNode(blocks, id)
  const src = findNodeById(blocks, id)
  if (!loc || !src) return { blocks, clonedId: null }
  const clone = cloneNodeWithNewIds(src)
  const next = insertNodeAtTarget(blocks, { ...loc, index: loc.index + 1 }, clone)
  return { blocks: next, clonedId: clone.id }
}

export function wrapNodeInColumns(blocks: PageBlock[], id: string): { blocks: PageBlock[]; colsId: string | null } {
  const loc = locateNode(blocks, id)
  const src = findNodeById(blocks, id)
  if (!loc || !src) return { blocks, colsId: null }
  const parentDepth = loc.parentId ? getDepthOfId(blocks, loc.parentId) : 0
  if (parentDepth + 1 + maxSubtreeDepth(src) > 4) return { blocks, colsId: null }

  const { blocks: stripped, removed } = removeNodeById(blocks, id)
  if (!removed) return { blocks, colsId: null }
  const cols = createBlock('columns')
  cols.slots = [[removed], []]
  const next = insertNodeAtTarget(stripped, loc, cols)
  return { blocks: next, colsId: cols.id }
}
