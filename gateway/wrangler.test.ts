import { unstable_readConfig } from 'wrangler'
import { describe, expect, it } from 'vitest'
import { LIMITERS } from './src/limiters.ts'

const config = unstable_readConfig({ config: 'wrangler.toml' })

describe('wrangler.toml', () => {
  it('should bind every limiter the worker reads', () => {
    const bindings = Object.values(LIMITERS).flatMap(({ client, network }) => [client, network])

    expect({ names: config.ratelimits.map(({ name }) => name).toSorted(), routes: config.routes, workersDev: config.workers_dev }).toEqual({
      names: bindings.toSorted(),
      routes: [{ pattern: 'relay.jobranger.no/*', zone_name: 'jobranger.no' }],
      workersDev: false,
    })
  })

  it('should keep request logs off', () => {
    expect({
      invocationLogs: config.observability?.logs?.invocation_logs,
      traces: config.observability?.traces?.enabled,
    }).toEqual({ invocationLogs: false, traces: false })
  })
})
