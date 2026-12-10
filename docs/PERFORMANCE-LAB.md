# v0.4 PerformanceLab 验收约定（开发候选）

开发基线：v0.3.2 / 885d00a。这里是实现与实机验收约定，不代表测试已经执行。

## 运行条件

仅任务专用隔离工程，Unity 2022.3.23f1，Windows x64 IL2CPP Development Player，D3D11；固定分辨率、随机种子、帧率/VSync、输入与工作量。禁止修改 SGAME。参照 AGENTS.md，证据留在工程外。

- CPU：固定输入的冗余计算，用 PerfLab.CpuWork marker 标识；修复后输出校验值必须一致。
- GC：周期性构建临时缓冲区，用 PerfLab.AllocationWork marker 标识；修复为复用缓冲区，同一输入和输出。
- Control：固定正常负载，保持逻辑不变。每 10 个逻辑帧触发缺陷，采样窗口包含完整周期。
- 预热至少 120 帧，明确 readiness 与逻辑帧范围；录制 180 帧并按事先定义的规则选连续 120 帧，禁止按结果选择窗口。实际捕获帧与逻辑帧映射必须有证据。
- timing（GC 栈关闭）与 gc-stacks（开启）独立运行，内存快照不进入测量窗口；每组基线和修复各 5 次独立运行。

## 阶段 A 验收（未执行）

1. 在隔离图形 Editor 预先打开 GC 栈，然后以 false 录制；再以 true 录制，确认实际录制模式及成功、取消、超时后的原始标志恢复。
2. 录制真实零分配、已知分配、仅工作线程分配与缺少 GC 数据的帧；对照 Profiler 原始计数器和样本，summary 与 GC 排序不能用零掩盖缺测。
3. 同一轮从 profiler_rank_frames、profiler_rank_markers 到 profiler_frame_paths 以及 profiler_gc_callstacks 回查原始 frame/thread/sample；保留未解析地址。
4. 实测录制中域重载、目标断开、错误 Player、旧结果/录制身份和进程回收。持久录制 ID、终态与目标身份仍待实现。
5. 保存 .data、JSON、Editor/Player 日志、Build GUID、构建产物及场景配置 SHA256；记录样本覆盖率、回归及工程/Hub 清理结果。
6. 通过 Go CI 与 Unity 实机回归后再合入；未经验证不得发布候选 UPM。

## 后续门禁（建议）

基线和候选各 5 轮、每轮 120 有效分析帧，覆盖率 100%。各轮 P95 的中位数改善至少 20%，目标 CPU marker 自身耗时改善至少 50%，目标 GC 分配改善至少 90%，控制负载退化不超过 5%。结果等价且功能测试通过。波动过大或条件不同应判为 inconclusive。

首批代码只解决 GC 模式和样本缺测判据；完整 Player 测试宿主、录制生命周期与 perf-capture/perf-compare 不在首批改动内。
