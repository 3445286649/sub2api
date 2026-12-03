import adminAccessKeys from './adminAccessKeys'
import mcp from './mcp'
import teams from './teams'
import landing from './landing'
import headerButtons from './headerButtons'
import common from './common'
import dashboard from './dashboard'
import channelMonitorV2 from './channelMonitorV2'
import batchImage from './batchImage'
import admin from './admin'
import misc from './misc'
import compat from './compat'
import local from './local'
import dailyCheckin from './dailyCheckin'
import backupRecharge from './backupRecharge'
import cryptoGateway from './cryptoGateway'
import invoice from './invoice'
import vendorStatus from './vendorStatus'
import tickets from './tickets'
import { mergeLocaleFallback } from '../merge'

const upstream = {
  ...headerButtons,
  adminAccessKeys,
  mcp,
  teams,
  ...landing,
  ...common,
  ...dashboard,
  ...channelMonitorV2,
  ...batchImage,
  admin,
  ...misc,
  ...vendorStatus,
  ...tickets,
}

const current = mergeLocaleFallback(mergeLocaleFallback(mergeLocaleFallback(upstream, local), dailyCheckin), backupRecharge)
export default mergeLocaleFallback(mergeLocaleFallback(mergeLocaleFallback(current, compat), cryptoGateway), invoice)
