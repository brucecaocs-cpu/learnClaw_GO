learnClaw_GO项目为learnClaw项目的GO实现

# GO改造要求
- 注意严格按照learnClaw的实现1：1复现
- GO语言版本为1.24
- 前端交互使用websocket协议，使用github.com/gorilla/websocket库实现
- 用户级别信息使用redis存储，序列化与反序列化使用protobuf版本 google.golang.org/protobuf v1.36.6
- 配置文件使用yaml文件进行管理，如需使用gRPC，则使用以下版本：google.golang.org/grpc v1.79.3与gateway v2.19.1
- 大模型接口使用调用中间层已经屏蔽，方便调用改造调用内部调用
- 如无必要，少引入三方开源依赖
- 开发过程不要修改learnClaw项目1，所有开发在learnClaw_GO文件夹下实现
- 改造完需要进行完整功能测试