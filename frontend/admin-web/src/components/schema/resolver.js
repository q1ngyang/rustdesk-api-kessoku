export function valueMatchesType (value, type) {
  const types = Array.isArray(type) ? type : [type]
  return types.some(candidate => {
    if (candidate === 'null') return value == null
    if (candidate === 'array') return Array.isArray(value)
    if (candidate === 'object') return value !== null && typeof value === 'object' && !Array.isArray(value)
    if (candidate === 'integer') return Number.isInteger(value)
    if (candidate === 'number') return typeof value === 'number'
    return typeof value === candidate
  })
}

export function schemaResolver (rootSchema) {
  function resolvePointer (reference) {
    if (!reference?.startsWith('#/')) return {}
    return reference.slice(2).split('/').reduce((value, part) => {
      const key = part.replace(/~1/g, '/').replace(/~0/g, '~')
      return value?.[key]
    }, rootSchema) || {}
  }

  function matchesCondition (condition, value) {
    if (condition === false) return false
    if (!condition || condition === true) return true
    if (condition.const !== undefined && value !== condition.const) return false
    if (condition.enum && !condition.enum.includes(value)) return false
    if (condition.type && !valueMatchesType(value,condition.type)) return false
    if (condition.required && !condition.required.every(key => Object.hasOwn(value ?? {}, key))) return false
    return Object.entries(condition.properties || {}).every(([key, rule]) =>
      !Object.hasOwn(value ?? {}, key) || matchesCondition(rule, value[key]))
  }

  function variantScore (schema, value) {
    const resolved = materialize(schema, value)
    let score = 0
    if (resolved.type && valueMatchesType(value, resolved.type)) score += 4
    if (resolved.const !== undefined && value === resolved.const) score += 8
    if (resolved.enum?.includes(value)) score += 6
    if (resolved.required?.every(key => value && Object.prototype.hasOwnProperty.call(value, key))) score += resolved.required.length * 2
    if (matchesCondition(resolved, value)) score += 1
    return score
  }

  // Conditional constraints must preserve the original types, references and siblings.
  function mergeSchema (base, addition) {
    if (base === false || addition === false) return false
    if (addition === true) return base
    const merged = { ...base, ...addition }
    if (base.properties || addition.properties) {
      const fields = { ...base.properties }
      for (const [key, rule] of Object.entries(addition.properties || {})) {
        const result = Object.hasOwn(fields,key) ? mergeSchema(fields[key],rule) : rule
        Object.defineProperty(fields, key, { value:result, enumerable:true, configurable:true })
      }
      merged.properties = fields
    }
    if (base.required || addition.required) merged.required = [...new Set([...(base.required || []), ...(addition.required || [])])]
    return merged
  }

  function materialize (input, value, seen = new Set()) {
    if (input === true) return {}
    if (input === false || !input || typeof input !== 'object') return {}
    let result = { ...(input || {}) }
    if (result.$ref && !seen.has(result.$ref)) {
      const nextSeen = new Set(seen)
      nextSeen.add(result.$ref)
      result = mergeSchema(materialize(resolvePointer(result.$ref), value, nextSeen), result)
      delete result.$ref
    }
    for (const clause of result.allOf || []) {
      const selected = clause.if
        ? (matchesCondition(clause.if, value) ? clause.then : clause.else)
        : clause
      if (selected) result = mergeSchema(result, materialize(selected, value, seen))
    }
    for (const variants of [result.oneOf, result.anyOf]) {
      if (!Array.isArray(variants) || variants.length === 0) continue
      const selected = [...variants].sort((left, right) => variantScore(right, value) - variantScore(left, value))[0]
      result = mergeSchema(result, materialize(selected, value, seen))
    }
    delete result.allOf
    delete result.oneOf
    delete result.anyOf
    return result
  }

  return materialize
}
