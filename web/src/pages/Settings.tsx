import { useEffect, useMemo, useState } from 'react'
import {
  AlertTriangle, Check, Folder, HardDrive, Plus, RefreshCw,
  Save, ScanSearch, Settings as SettingsIcon, Video, Waves, X,
} from 'lucide-react'
import {
  getCameras,
  getInferenceStatus,
  getScanCandidates,
  getSettings,
  getWatchStatus,
  rescanVideos,
  saveSettings,
  startWatch,
  stopWatch,
  validateVideoRootPath,
} from '../lib/api'
import {
  DEFAULT_IDENTITY_CATEGORIES,
  normalizeIdentityCategories,
  type IdentityCategory,
} from '../lib/categories'

type VideoRoot = {
  id?: number
  name: string
  path: string
  enabled: boolean
  watchEnabled: boolean
  valid?: boolean | null
  error?: string
}

export default function SettingsPage() {
  const [loading, setLoading] = useState(true)
  const [saving, setSaving] = useState(false)
  const [saved, setSaved] = useState(false)
  const [error, setError] = useState('')
  const [videoRoots, setVideoRoots] = useState<VideoRoot[]>([])
  const [fps, setFps] = useState('1')
  const [summaryTime, setSummaryTime] = useState('08:00')
  const [detConfidence, setDetConfidence] = useState('0.5')
  const [faceConfidence, setFaceConfidence] = useState('0.65')
  const [faceMinClusterSamples, setFaceMinClusterSamples] = useState('5')
  const [faceClusterDistanceThreshold, setFaceClusterDistanceThreshold] = useState('0.42')
  const [bodyConfidence, setBodyConfidence] = useState('0.45')
  const [bodyMinClusterSamples, setBodyMinClusterSamples] = useState('4')
  const [bodyClusterDistanceThreshold, setBodyClusterDistanceThreshold] = useState('0.28')
  const [maxGpuWorkers, setMaxGpuWorkers] = useState('1')
  const [password, setPassword] = useState('')
  const [retentionDays, setRetentionDays] = useState('90')
  const [thumbnailRetention, setThumbnailRetention] = useState('30')
  const [identityCategories, setIdentityCategories] = useState<IdentityCategory[]>(DEFAULT_IDENTITY_CATEGORIES)
  const [cameras, setCameras] = useState<any[]>([])
  const [scanCandidates, setScanCandidates] = useState<any[]>([])
  const [watchStatus, setWatchStatus] = useState<any>({})
  const [inferenceStatus, setInferenceStatus] = useState<any>(null)
  const [selectedRootIds, setSelectedRootIds] = useState<number[]>([])
  const [selectedCameraIds, setSelectedCameraIds] = useState<number[]>([])
  const [selectedDates, setSelectedDates] = useState<string[]>([])
  const [rescanResult, setRescanResult] = useState<any>(null)
  const [busyAction, setBusyAction] = useState('')

  useEffect(() => {
    void loadAll()
  }, [])

  async function loadAll() {
    setLoading(true)
    setError('')
    try {
      const [settings, fetchedCameras, candidates, watch, inference] = await Promise.all([
        getSettings(),
        getCameras(),
        getScanCandidates().catch(() => ({ videoRoots: [] })),
        getWatchStatus().catch(() => ({})),
        getInferenceStatus().catch(() => null),
      ])
      setFps(String(settings.fps ?? '1'))
      setSummaryTime(String(settings.summaryTime ?? '08:00'))
      setDetConfidence(String(settings.detectionConfidence ?? '0.5'))
      setFaceConfidence(String(settings.faceConfidence ?? '0.65'))
      setFaceMinClusterSamples(String(settings.faceMinClusterSamples ?? '5'))
      setFaceClusterDistanceThreshold(String(settings.faceClusterDistanceThreshold ?? '0.42'))
      setBodyConfidence(String(settings.bodyConfidence ?? settings.detectionConfidence ?? '0.45'))
      setBodyMinClusterSamples(String(settings.bodyMinClusterSamples ?? '4'))
      setBodyClusterDistanceThreshold(String(settings.bodyClusterDistanceThreshold ?? '0.28'))
      setMaxGpuWorkers(String(settings.maxGpuWorkers ?? '1'))
      setPassword(String(settings.password ?? ''))
      setRetentionDays(String(settings.retentionDays ?? '90'))
      setThumbnailRetention(String(settings.thumbnailRetention ?? '30'))
      setIdentityCategories(normalizeIdentityCategories(settings.identityCategories))
      setVideoRoots(
        Array.isArray(settings.videoRoots) && settings.videoRoots.length > 0
          ? settings.videoRoots.map((root: any) => ({ ...root, valid: null, error: '' }))
          : [{ name: 'Root 1', path: '', enabled: true, watchEnabled: false, valid: null, error: '' }],
      )
      setCameras(fetchedCameras)
      setScanCandidates(Array.isArray(candidates.videoRoots) ? candidates.videoRoots : [])
      setWatchStatus(watch || {})
      setInferenceStatus(inference)
      setSelectedRootIds(Array.isArray(settings.videoRoots) ? settings.videoRoots.map((root: any) => root.id).filter(Boolean) : [])
    } catch (err) {
      setError(err instanceof Error ? err.message : '加载设置失败')
    } finally {
      setLoading(false)
    }
  }

  async function handleSave() {
    setSaving(true)
    setError('')
    try {
      await saveSettings({
        fps: Number(fps),
        summary_time: summaryTime,
        detection_confidence: Number(detConfidence),
        face_confidence: Number(faceConfidence),
        face_min_cluster_samples: Number(faceMinClusterSamples),
        face_cluster_distance_threshold: Number(faceClusterDistanceThreshold),
        body_confidence: Number(bodyConfidence),
        body_min_cluster_samples: Number(bodyMinClusterSamples),
        body_cluster_distance_threshold: Number(bodyClusterDistanceThreshold),
        max_gpu_workers: Number(maxGpuWorkers),
        password,
        retention_days: Number(retentionDays),
        thumbnail_retention: Number(thumbnailRetention),
        identity_categories: identityCategories.map((category) => ({
          value: category.value,
          label: category.label,
          builtin: category.builtin,
        })),
        video_roots: videoRoots.map((root) => ({
          name: root.name || root.path,
          path: root.path,
          enabled: root.enabled,
          watch_enabled: root.watchEnabled,
        })),
      })
      setSaved(true)
      setTimeout(() => setSaved(false), 1800)
      await loadAll()
    } catch (err) {
      setError(err instanceof Error ? err.message : '保存失败')
    } finally {
      setSaving(false)
    }
  }

  async function validateRoot(index: number) {
    const root = videoRoots[index]
    if (!root?.path) return
    setBusyAction(`validate-${index}`)
    try {
      const result = await validateVideoRootPath(root.path)
      setVideoRoots((prev) => prev.map((item, idx) => idx === index ? {
        ...item,
        valid: result.valid,
        error: result.valid ? '' : result.error || '路径无效',
      } : item))
    } catch (err) {
      setVideoRoots((prev) => prev.map((item, idx) => idx === index ? {
        ...item,
        valid: false,
        error: err instanceof Error ? err.message : '校验失败',
      } : item))
    } finally {
      setBusyAction('')
    }
  }

  async function handleDiscover() {
    setBusyAction('discover')
    setError('')
    try {
      await handleSave()
      const candidates = await getScanCandidates()
      setScanCandidates(Array.isArray(candidates.videoRoots) ? candidates.videoRoots : [])
    } catch (err) {
      setError(err instanceof Error ? err.message : '扫描识别失败')
    } finally {
      setBusyAction('')
    }
  }

  async function handleHistoryScan() {
    setBusyAction('history-scan')
    setError('')
    try {
      const result = await rescanVideos({
        root_ids: selectedRootIds,
        camera_ids: selectedCameraIds,
        dates: selectedDates,
        mode: 'history',
      })
      setRescanResult(result.result || result)
      const refreshedCameras = await getCameras()
      setCameras(refreshedCameras)
    } catch (err) {
      setError(err instanceof Error ? err.message : '补扫描失败')
    } finally {
      setBusyAction('')
    }
  }

  async function toggleWatch(shouldStart: boolean) {
    setBusyAction(shouldStart ? 'watch-start' : 'watch-stop')
    setError('')
    try {
      const data = shouldStart ? await startWatch() : await stopWatch()
      setWatchStatus(data.watch || {})
    } catch (err) {
      setError(err instanceof Error ? err.message : '监听状态更新失败')
    } finally {
      setBusyAction('')
    }
  }

  const candidateCameras = useMemo(() => {
    const byName = new Map<string, { rootId: number; rootName: string; name: string; dates: string[] }>()
    scanCandidates.forEach((root: any) => {
      ;(root.cameras || []).forEach((camera: any) => {
        const key = `${root.id}:${camera.name}`
        byName.set(key, {
          rootId: root.id,
          rootName: root.name,
          name: camera.name,
          dates: Array.isArray(camera.dates) ? camera.dates : [],
        })
      })
    })
    return Array.from(byName.values())
  }, [scanCandidates])

  const availableDates = useMemo(() => {
    const values = new Set<string>()
    candidateCameras.forEach((camera) => {
      if (selectedRootIds.length > 0 && !selectedRootIds.includes(camera.rootId)) return
      camera.dates.forEach((date) => values.add(date))
    })
    return Array.from(values).sort()
  }, [candidateCameras, selectedRootIds])

  if (loading) {
    return <Panel title="系统设置">加载中...</Panel>
  }

  return (
    <div>
      <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', marginBottom: 16 }}>
        <div>
          <h2 style={{ fontSize: 20, fontWeight: 600, margin: 0 }}>系统设置</h2>
          <p style={{ fontSize: 13, color: 'var(--text-muted)', margin: '4px 0 0' }}>
            管理录像目录、历史补扫和实时目录监听
          </p>
        </div>
        <button onClick={handleSave} disabled={saving} style={{ ...actionBtn, background: 'var(--accent-blue)', color: '#fff', borderColor: 'var(--accent-blue)' }}>
          {saved ? <><Check size={14} /> 已保存</> : <><Save size={14} /> {saving ? '保存中...' : '保存设置'}</>}
        </button>
      </div>

      {error && (
        <div style={errorBox}>
          <AlertTriangle size={14} />
          <span>{error}</span>
        </div>
      )}

      {inferenceStatus && (
        <div style={{ ...errorBox, color: inferenceStatus.gpu ? 'var(--text-secondary)' : 'var(--accent-red)', borderColor: inferenceStatus.gpu ? 'var(--border-color)' : 'rgba(248,113,113,0.4)' }}>
          <AlertTriangle size={14} />
          <span>
            {inferenceStatus.gpu
              ? `GPU-only 已启用: ${inferenceStatus.mode || 'mps/coreml'}`
              : `GPU-only 模式阻塞: ${inferenceStatus.error || '推理后端不可用'}`}
          </span>
        </div>
      )}

      <div style={{ display: 'grid', gridTemplateColumns: '1.2fr 0.8fr', gap: 20 }}>
        <div style={{ display: 'flex', flexDirection: 'column', gap: 20 }}>
          <Panel title="通用配置" icon={<SettingsIcon size={16} color="var(--accent-blue)" />}>
            <FormRow label="抽帧频率">
              <input value={fps} onChange={(e) => setFps(e.target.value)} style={formInput} />
            </FormRow>
            <FormRow label="摘要时间">
              <input type="time" value={summaryTime} onChange={(e) => setSummaryTime(e.target.value)} style={formInput} />
            </FormRow>
            <FormRow label="通用检测阈值">
              <input value={detConfidence} onChange={(e) => setDetConfidence(e.target.value)} style={formInput} />
            </FormRow>
            <FormRow label="最大并发">
              <input value={maxGpuWorkers} onChange={(e) => setMaxGpuWorkers(e.target.value)} style={formInput} />
            </FormRow>
            <FormRow label="访问密码">
              <input type="password" value={password} onChange={(e) => setPassword(e.target.value)} style={formInput} />
            </FormRow>
            <FormRow label="保留天数">
              <input value={retentionDays} onChange={(e) => setRetentionDays(e.target.value)} style={formInput} />
            </FormRow>
            <FormRow label="缩略图保留">
              <input value={thumbnailRetention} onChange={(e) => setThumbnailRetention(e.target.value)} style={formInput} />
            </FormRow>
          </Panel>

          <Panel title="人脸识别设置" icon={<SettingsIcon size={16} color="var(--accent-blue)" />}>
            <TunedNumber
              label="识别人脸的置信度阈值"
              value={faceConfidence}
              min={0.5}
              max={0.99}
              step={0.01}
              onChange={setFaceConfidence}
              help="调高后更准确但会过滤远景小脸；调低后命中更多，但误检和错误身份会增加。修改后需要重新识别。"
            />
            <TunedNumber
              label="生成身份的最少样本数"
              value={faceMinClusterSamples}
              min={2}
              max={100}
              step={1}
              onChange={setFaceMinClusterSamples}
              help="调高后可减少路人或单帧误检生成身份；调低后会生成更多候选身份。修改后需要重新聚合或重新识别。"
            />
            <TunedNumber
              label="生成人脸身份的相似度差异阈值"
              value={faceClusterDistanceThreshold}
              min={0.1}
              max={1}
              step={0.01}
              onChange={setFaceClusterDistanceThreshold}
              help="调高后更容易把相似人脸合到同一身份；调低后拆分更细但可能再次出现大量身份。修改后需要重新聚合或重新识别。"
            />
          </Panel>

          <Panel title="人形识别设置" icon={<SettingsIcon size={16} color="var(--accent-green)" />}>
            <TunedNumber
              label="识别人形的置信度阈值"
              value={bodyConfidence}
              min={0.3}
              max={0.99}
              step={0.01}
              onChange={setBodyConfidence}
              help="调高后会过滤远景、遮挡和低质量人形；调低后命中更多，但会增加误检和噪声候选身份。修改后需要重新识别。"
            />
            <TunedNumber
              label="生成人形身份的最少样本数"
              value={bodyMinClusterSamples}
              min={2}
              max={100}
              step={1}
              onChange={setBodyMinClusterSamples}
              help="调高后可减少路人、偶发出现和单帧误检生成人形身份；调低后会生成更多候选身份。修改后需要重新聚合或重新识别。"
            />
            <TunedNumber
              label="生成人形身份的相似度差异阈值"
              value={bodyClusterDistanceThreshold}
              min={0.1}
              max={1}
              step={0.01}
              onChange={setBodyClusterDistanceThreshold}
              help="调高后更容易把相似人形合到同一身份；调低后拆分更细但会出现更多人形候选。修改后需要重新聚合或重新识别。"
            />
          </Panel>

          <div id="identity-categories">
          <Panel title="身份分类管理" icon={<SettingsIcon size={16} color="var(--accent-blue)" />}>
            <div style={{ fontSize: 12, color: 'var(--text-muted)', lineHeight: 1.7, marginBottom: 14 }}>
              管理人脸管理、人形管理和检索页使用的分类。保留分类可改显示名称，但不能删除；新增自定义分类不会自动参与儿童/陌生人规则。
            </div>
            <div style={{ display: 'flex', flexDirection: 'column', gap: 10 }}>
              {identityCategories.map((category, index) => (
                <div key={category.value} style={rootCard}>
                  <div style={{ display: 'grid', gridTemplateColumns: '140px 1fr auto', gap: 8, alignItems: 'center' }}>
                    <div style={{ fontSize: 12, color: 'var(--text-muted)' }}>
                      {category.builtin ? '保留分类' : '自定义分类'}
                    </div>
                    <input
                      aria-label={`分类-${category.value}`}
                      value={category.label}
                      onChange={(e) => setIdentityCategories((prev) => prev.map((item, idx) => idx === index ? { ...item, label: e.target.value } : item))}
                      placeholder="分类显示名称"
                      style={formInput}
                    />
                    <button
                      onClick={() => setIdentityCategories((prev) => prev.filter((_, idx) => idx !== index))}
                      disabled={category.builtin}
                      style={{ ...smallBtn, opacity: category.builtin ? 0.5 : 1, cursor: category.builtin ? 'not-allowed' : 'pointer' }}
                      title={category.builtin ? '保留分类不可删除' : '删除分类'}
                    >
                      <X size={12} />
                    </button>
                  </div>
                  <div style={{ fontSize: 11, color: 'var(--text-muted)', marginTop: 8 }}>
                    标识值: {category.value}
                  </div>
                </div>
              ))}
            </div>
            <div style={{ display: 'flex', gap: 8, marginTop: 14 }}>
              <button
                onClick={() => setIdentityCategories((prev) => [...prev, {
                  value: `custom_${Date.now()}`,
                  label: `自定义分类${prev.filter((item) => !item.builtin).length + 1}`,
                  builtin: false,
                }])}
                style={actionBtn}
              >
                <Plus size={14} /> 添加分类
              </button>
            </div>
          </Panel>
          </div>

          <Panel title="录像目录列表" icon={<Folder size={16} color="var(--accent-blue)" />}>
            <div style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
              {videoRoots.map((root, index) => (
                <div key={index} style={rootCard}>
                  <div style={{ display: 'grid', gridTemplateColumns: '140px 1fr auto auto auto', gap: 8, alignItems: 'center' }}>
                    <input
                      value={root.name}
                      onChange={(e) => setVideoRoots((prev) => prev.map((item, idx) => idx === index ? { ...item, name: e.target.value } : item))}
                      placeholder="目录名称"
                      style={formInput}
                    />
                    <input
                      value={root.path}
                      onChange={(e) => setVideoRoots((prev) => prev.map((item, idx) => idx === index ? { ...item, path: e.target.value, valid: null, error: '' } : item))}
                      placeholder="/absolute/path/to/@TimeLapse"
                      style={{ ...formInput, width: '100%' }}
                    />
                    <label style={checkboxLabel}>
                      <input
                        type="checkbox"
                        checked={root.enabled}
                        onChange={(e) => setVideoRoots((prev) => prev.map((item, idx) => idx === index ? { ...item, enabled: e.target.checked } : item))}
                      />
                      启用
                    </label>
                    <label style={checkboxLabel}>
                      <input
                        type="checkbox"
                        checked={root.watchEnabled}
                        onChange={(e) => setVideoRoots((prev) => prev.map((item, idx) => idx === index ? { ...item, watchEnabled: e.target.checked } : item))}
                      />
                      实时监听
                    </label>
                    <div style={{ display: 'flex', gap: 6 }}>
                      <button onClick={() => void validateRoot(index)} disabled={busyAction === `validate-${index}`} style={smallBtn}>
                        校验
                      </button>
                      <button onClick={() => setVideoRoots((prev) => prev.filter((_, idx) => idx !== index))} style={smallBtn}>
                        <X size={12} />
                      </button>
                    </div>
                  </div>
                  <div style={{ fontSize: 12, color: root.valid === true ? 'var(--accent-green)' : root.valid === false ? 'var(--accent-red)' : 'var(--text-muted)' }}>
                    {root.valid === true ? '路径可用' : root.valid === false ? (root.error || '路径不可用') : (root.error || '未校验')}
                  </div>
                </div>
              ))}
            </div>
            <div style={{ display: 'flex', gap: 8, marginTop: 14 }}>
              <button
                onClick={() => setVideoRoots((prev) => [...prev, { name: `Root ${prev.length + 1}`, path: '', enabled: true, watchEnabled: false, valid: null, error: '' }])}
                style={actionBtn}
              >
                <Plus size={14} /> 添加目录
              </button>
              <button onClick={() => void handleDiscover()} disabled={busyAction === 'discover'} style={actionBtn}>
                <ScanSearch size={14} /> 扫描识别摄像头
              </button>
            </div>
          </Panel>

          <Panel title="历史补扫" icon={<Video size={16} color="var(--accent-blue)" />}>
            <SectionTitle>选择目录</SectionTitle>
            <ChoiceGrid
              items={scanCandidates.map((root: any) => ({ id: root.id, label: `${root.name} · ${root.path}` }))}
              selected={selectedRootIds}
              onToggle={(id) => {
                if (typeof id !== 'number') return
                setSelectedRootIds((prev) => prev.includes(id) ? prev.filter((value) => value !== id) : [...prev, id])
              }}
            />
            <SectionTitle>选择摄像头</SectionTitle>
            <ChoiceGrid
              items={candidateCameras
                .filter((camera) => selectedRootIds.length === 0 || selectedRootIds.includes(camera.rootId))
                .map((camera) => {
                  const realCamera = cameras.find((item) => item.name === camera.name && item.rootId === camera.rootId)
                  return { id: realCamera?.id || `${camera.rootId}:${camera.name}`, label: `${camera.name} @ ${camera.rootName}` }
                })}
              selected={selectedCameraIds}
              onToggle={(id) => {
                if (typeof id !== 'number') return
                setSelectedCameraIds((prev) => prev.includes(id) ? prev.filter((value) => value !== id) : [...prev, id])
              }}
            />
            <SectionTitle>选择日期</SectionTitle>
            <ChoiceGrid
              items={availableDates.map((date) => ({ id: date, label: date }))}
              selected={selectedDates}
              onToggle={(id) => {
                if (typeof id !== 'string') return
                setSelectedDates((prev) => prev.includes(id) ? prev.filter((value) => value !== id) : [...prev, id])
              }}
            />
            <div style={{ display: 'flex', gap: 8, marginTop: 14 }}>
              <button onClick={() => void handleHistoryScan()} disabled={busyAction === 'history-scan'} style={actionBtn}>
                <RefreshCw size={14} /> {busyAction === 'history-scan' ? '补扫中...' : '开始补扫描'}
              </button>
            </div>
            {rescanResult && (
              <div style={infoBox}>
                发现 {rescanResult.camerasFound || 0} 个摄像头，新增 {rescanResult.newVideos || 0} 个录像文件。
              </div>
            )}
          </Panel>
        </div>

        <div style={{ display: 'flex', flexDirection: 'column', gap: 20 }}>
          <Panel title="实时扫描" icon={<Waves size={16} color="var(--accent-blue)" />}>
            <div style={{ display: 'flex', gap: 8, marginBottom: 12 }}>
              <button onClick={() => void toggleWatch(true)} disabled={busyAction === 'watch-start'} style={actionBtn}>
                启动监听
              </button>
              <button onClick={() => void toggleWatch(false)} disabled={busyAction === 'watch-stop'} style={actionBtn}>
                停止监听
              </button>
              <button onClick={() => void loadAll()} style={actionBtn}>
                <RefreshCw size={14} /> 刷新
              </button>
            </div>
            <div style={{ fontSize: 13, color: 'var(--text-secondary)', lineHeight: 1.8 }}>
              <div>状态: {watchStatus.running ? '监听中' : '未启动'}</div>
              <div>监听目录数: {watchStatus.watchedRoots || 0}</div>
              <div>最近错误: {watchStatus.lastError || '无'}</div>
            </div>
            <SectionTitle>最近事件</SectionTitle>
            <div style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
              {(watchStatus.recentEvents || []).length > 0 ? (watchStatus.recentEvents || []).map((item: string, index: number) => (
                <div key={index} style={eventRow}>{item}</div>
              )) : <div style={{ fontSize: 12, color: 'var(--text-muted)' }}>暂无监听事件</div>}
            </div>
          </Panel>

          <Panel title="已识别摄像头" icon={<Video size={16} color="var(--accent-blue)" />}>
            <div style={{ display: 'flex', flexDirection: 'column', gap: 8 }}>
              {cameras.length > 0 ? cameras.map((camera) => (
                <div key={camera.id} style={eventRow}>
                  <div style={{ fontSize: 13, fontWeight: 500 }}>{camera.name}</div>
                  <div style={{ fontSize: 11, color: 'var(--text-muted)' }}>
                    root_id={camera.rootId || 0} · {camera.enabled ? '已启用' : '已停用'}
                  </div>
                </div>
              )) : <div style={{ fontSize: 12, color: 'var(--text-muted)' }}>尚未识别到摄像头</div>}
            </div>
          </Panel>

          <Panel title="存储信息" icon={<HardDrive size={16} color="var(--accent-blue)" />}>
            <div style={{ fontSize: 12, color: 'var(--text-muted)', lineHeight: 1.8 }}>
              存储统计仍以当前后端返回值为准，待后端目录体积统计补完后这里会展示真实数据库、缩略图和截图占用。
            </div>
          </Panel>
        </div>
      </div>
    </div>
  )
}

function Panel({ title, icon, children }: { title: string; icon?: React.ReactNode; children: React.ReactNode }) {
  return (
    <div style={{ background: 'var(--bg-secondary)', borderRadius: 10, border: '1px solid var(--border-color)', padding: 18 }}>
      <div style={{ display: 'flex', alignItems: 'center', gap: 8, marginBottom: 14 }}>
        {icon}
        <h3 style={{ fontSize: 15, fontWeight: 600, margin: 0 }}>{title}</h3>
      </div>
      {children}
    </div>
  )
}

function FormRow({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 12, padding: '8px 0', borderBottom: '1px solid var(--border-color)' }}>
      <div style={{ fontSize: 13, color: 'var(--text-secondary)' }}>{label}</div>
      {children}
    </div>
  )
}

function SectionTitle({ children }: { children: React.ReactNode }) {
  return <div style={{ fontSize: 12, color: 'var(--text-muted)', margin: '8px 0 6px' }}>{children}</div>
}

function TunedNumber({
  label,
  value,
  min,
  max,
  step,
  help,
  onChange,
}: {
  label: string
  value: string
  min: number
  max: number
  step: number
  help: string
  onChange: (value: string) => void
}) {
  return (
    <div style={{ padding: '10px 0', borderBottom: '1px solid var(--border-color)' }}>
      <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 12 }}>
        <div style={{ fontSize: 13, color: 'var(--text-secondary)', fontWeight: 500 }}>{label}</div>
        <input value={value} onChange={(e) => onChange(e.target.value)} style={{ ...formInput, width: 96 }} />
      </div>
      <input
        aria-label={label}
        type="range"
        min={min}
        max={max}
        step={step}
        value={Number(value)}
        onChange={(e) => onChange(e.target.value)}
        style={{ width: '100%', marginTop: 10 }}
      />
      <div style={{ fontSize: 12, color: 'var(--text-muted)', lineHeight: 1.6 }}>
        范围值: {min} - {max}。{help}
      </div>
    </div>
  )
}

function ChoiceGrid({
  items,
  selected,
  onToggle,
}: {
  items: Array<{ id: number | string; label: string }>
  selected: Array<number | string>
  onToggle: (id: number | string) => void
}) {
  if (items.length === 0) {
    return <div style={{ fontSize: 12, color: 'var(--text-muted)' }}>暂无可选项</div>
  }
  return (
    <div style={{ display: 'flex', flexWrap: 'wrap', gap: 8 }}>
      {items.map((item) => {
        const active = selected.includes(item.id)
        return (
          <button key={String(item.id)} onClick={() => onToggle(item.id)} style={{
            padding: '6px 10px',
            borderRadius: 6,
            border: `1px solid ${active ? 'var(--accent-blue)' : 'var(--border-color)'}`,
            background: active ? 'rgba(75,131,255,0.12)' : 'transparent',
            color: active ? 'var(--accent-blue)' : 'var(--text-secondary)',
            fontSize: 12,
            cursor: 'pointer',
          }}>
            {item.label}
          </button>
        )
      })}
    </div>
  )
}

const actionBtn: React.CSSProperties = {
  display: 'flex',
  alignItems: 'center',
  gap: 6,
  padding: '8px 12px',
  borderRadius: 8,
  border: '1px solid var(--border-color)',
  background: 'transparent',
  color: 'var(--text-secondary)',
  cursor: 'pointer',
  fontSize: 12,
}

const smallBtn: React.CSSProperties = {
  padding: '6px 8px',
  borderRadius: 6,
  border: '1px solid var(--border-color)',
  background: 'transparent',
  color: 'var(--text-secondary)',
  cursor: 'pointer',
  fontSize: 12,
  display: 'flex',
  alignItems: 'center',
  justifyContent: 'center',
}

const formInput: React.CSSProperties = {
  minWidth: 140,
  padding: '7px 10px',
  borderRadius: 6,
  border: '1px solid var(--border-color)',
  background: 'var(--bg-tertiary)',
  color: 'var(--text-primary)',
  fontSize: 12,
  outline: 'none',
}

const checkboxLabel: React.CSSProperties = {
  display: 'flex',
  alignItems: 'center',
  gap: 4,
  fontSize: 12,
  color: 'var(--text-secondary)',
}

const rootCard: React.CSSProperties = {
  padding: 12,
  borderRadius: 8,
  border: '1px solid var(--border-color)',
  background: 'var(--bg-tertiary)',
  display: 'flex',
  flexDirection: 'column',
  gap: 8,
}

const errorBox: React.CSSProperties = {
  display: 'flex',
  alignItems: 'center',
  gap: 8,
  padding: '10px 12px',
  borderRadius: 8,
  marginBottom: 16,
  background: 'rgba(248,113,113,0.08)',
  border: '1px solid rgba(248,113,113,0.25)',
  color: 'var(--accent-red)',
  fontSize: 12,
}

const infoBox: React.CSSProperties = {
  marginTop: 12,
  padding: '10px 12px',
  borderRadius: 8,
  background: 'rgba(52,211,153,0.08)',
  border: '1px solid rgba(52,211,153,0.25)',
  color: 'var(--accent-green)',
  fontSize: 12,
}

const eventRow: React.CSSProperties = {
  padding: '8px 10px',
  borderRadius: 8,
  border: '1px solid var(--border-color)',
  background: 'var(--bg-tertiary)',
}
