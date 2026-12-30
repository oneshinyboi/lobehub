// The composited status shimmer is one implementation. It lives next to the
// conversation surface that first introduced it (its unit test pins that file
// and its stylesheet source), and is re-exported here so every feature and
// builtin-tool package consumes it through `@lobechat/shared-tool-ui/components`.
export {
  default,
  default as StatusShimmer,
  type StatusShimmerProps,
  styles as statusShimmerStyles,
} from '../../../../../src/features/Conversation/ChatInput/OpStatusTray/StatusShimmer';
