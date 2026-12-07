# HeroUI v3 开发速查与 Renewa 前端架构蓝图（HEROUI_V3_NOTES.md）

> 本文档严格依据本机 `~/.local/share/heroui-agents/.heroui-docs/react/` 真实文档、示例源码及 Release Notes（至 `v3.2.8`）核验整理，作为 Renewa 前端（`apps/web`）的唯一组件规范参考。**禁止凭 HeroUI v2 / NextUI 记忆编写组件代码**；Wave 2 依赖安装完成后，亦可直接交叉核对 `node_modules/@heroui/react/docs/llms.txt`。

---

## 1. 工程接入与基础约定

### 1.1 CSS 入口导入顺序（硬性规则）
`apps/web/src/styles/index.css` 中必须严格保持 `tailwindcss` 在前、`@heroui/styles` 紧随其后：

```css
@import "tailwindcss";
@import "@heroui/styles";

:root {
  /* HeroUI v3 默认 tooltip 延迟高达 1500ms / 500ms，管理后台需调快 */
  --tooltip-delay: 250ms;
  --tooltip-close-delay: 120ms;
}
```

### 1.2 无 Provider 架构与根挂载点
- **无需 `<HeroUIProvider>`**：HeroUI v3 基于 CSS 变量与 React Aria 原语，无需顶层主题 Provider。
- **应用壳层样式**：`index.html` 的 `<body>`（或根容器）必须设置 `class="bg-background text-foreground antialiased"`，确保页面画布随主题自动切换。
- **全局 Toast 挂载**：在根路由组件内挂载一次 `<Toast.Provider placement="bottom end" />`（或 `"top end"`）。
- **滚动条控制**：HeroUI 内置细滚动条（`scrollbar-width: thin`），可通过 `data-scrollbar="thin" | "default" | "none"` 或工具类 `scrollbar` / `scrollbar-none` 控制局部区域。

---

## 2. 深浅色主题与语义化 Token

### 2.1 主题切换（Vite / React SPA）
`@heroui/react` 内置 `useTheme` Hook（无需引入 `next-themes`）：
- 自动持久化至 `localStorage`；
- 解析 `"system"`（响应系统 `prefers-color-scheme`）；
- 同时向 `<html>` 写入 `.dark` / `.light` class 与 `data-theme="dark"` / `data-theme="light"` 属性。

```tsx
import { useTheme } from "@heroui/react";

// 全应用仅在根 ThemeContext 中调用一次 useTheme("system")，向下透传 theme / resolvedTheme / setTheme
const { theme, resolvedTheme, setTheme } = useTheme("system");
// setTheme("light" | "dark" | "system")
```

> **注意**：全应用只允许存在**一个**主题控制器；切勿在多个组件重复调用 `useTheme()` 导致状态不同步。

### 2.2 语义化 Color & Surface Token 速查
严禁硬编码灰阶 hex 色值，一律使用 HeroUI v3 映射至 Tailwind v4 `@theme inline` 的语义类：

| 语义层级 | 背景类 | 前景/文本类 | 典型用途 |
| :--- | :--- | :--- | :--- |
| 页面画布 | `bg-background` / `bg-background-secondary` | `text-foreground` / `text-muted` | AppShell 画布、次级导航栏 |
| 卡片表面 | `bg-surface` / `bg-surface-secondary` / `bg-surface-tertiary` | `text-surface-foreground` | Bento 卡片、分组面板、嵌套块 |
| 浮层表面 | `bg-overlay` | `text-overlay-foreground` | Modal、Drawer、Popover、⌘K 浮层 |
| 表单控件 | `bg-field` / `hover:bg-field-hover` | `text-field-foreground` / `placeholder:text-field-placeholder` | 输入框、选择器（`rounded-field`、`shadow-field`） |
| 品牌强调 | `bg-accent` / `bg-accent-soft` | `text-accent-foreground` / `text-accent-soft-foreground` | 主操作、高亮指标、选中态 |
| 状态语义 | `bg-success` / `bg-warning` / `bg-danger`（均支持 `-soft`） | `text-success-soft-foreground` 等 | 在线/将到期/离线告警/Diff 增删 |
| 边框与阴影 | `border-border`、`border-separator` | `shadow-surface`、`shadow-overlay` | 卡片描边、分割线、浮层投影 |

> **Surface 内表单控件铁律**：任何放置在 `<Surface>`、`<Card>`、`<Drawer>`、`<Modal>` 内部的表单控件（`Input`、`TextArea`、`InputGroup`、`SearchField`、`NumberField`、`Select`、`ComboBox`、`DateField.Group`、`Checkbox`），必须传递 `variant="secondary"` 以获得无阴影、与卡片背景区分开的填充样式（旧版 `isInSurface` prop 已彻底移除）。

---

## 3. 组合模式、TypeScript 类型与路由集成

1. **复合组件推荐写法**：直接用主导出作为根，无需 `.Root` 后缀（`.Root` 与具名子组件导出如 `CardHeader` 亦兼容）：
   ```tsx
   <Card><Card.Header><Card.Title>...</Card.Title></Card.Header><Card.Content>...</Card.Content></Card>
   ```
2. **TypeScript 类型导入**：命名空间语法 `Button.RootProps` **不支持**，请使用具名类型导入或索引语法：
   ```tsx
   import type { ButtonRootProps, Key, Selection, SortDescriptor } from "@heroui/react";
   // 或 type MyProps = Button["RootProps"];
   ```
3. **与 `@tanstack/react-router` 集成**：
   - `asChild` 在绝大多数组件中已移除（仅 Radix 驱动的 `Avatar.Image` 保留 `asChild`）。
   - 将路由 `<Link>` 渲染为按钮或链接样式，优先使用 `@heroui/styles`（或 `@heroui/react` 重导出）的 `buttonVariants` / `linkVariants`：
     ```tsx
     import { Link } from "@tanstack/react-router";
     import { buttonVariants } from "@heroui/styles";

     <Link to="/assets" className={buttonVariants({ variant: "secondary", size: "sm" })}>
       全部资产
     </Link>
     ```
   - 或在支持 `render` prop 的轻量组件（`Button`、`Link`、`Tabs.Tab` 等）中传入 `render={({ ref, ...domProps }) => ...}`（注意必须返回匹配的原生语义标签，如 `<button>` 不可替换为 `<a>`）。

---

## 4. 核心组件核验速查表

> 所有代码片段均按 `v3.2.x`（React Aria 1.18）真实 API 核验。

### 4.1 布局与数据展示

#### `Card` / `Surface` / `Separator`
- `Card`：`variant?: "transparent" | "default" | "secondary" | "tertiary"`（默认 `"default"`）。
- 子组件：`Card.Header`、`Card.Title`（`h3`）、`Card.Description`（`p`）、`Card.Content`（**非 `CardBody`**）、`Card.Footer`。
- `Surface`：`variant?: "transparent" | "default" | "secondary" | "tertiary"`，向下提供 `SurfaceContext`。
- `Separator`：`orientation?: "horizontal" | "vertical"`、`variant?: "default" | "secondary" | "tertiary"`、`isDecorative?: boolean`（纯装饰分隔线建议开启）。

#### `Chip` vs `Badge`（极易混淆！）
- **`Chip`（独立标签/状态胶囊）**：
  - `color?: "default" | "accent" | "success" | "warning" | "danger"`（**没有 `primary`/`secondary` color**）
  - `variant?: "primary" | "secondary" | "tertiary" | "soft"`（默认 `"secondary"`）
  - `size?: "sm" | "md" | "lg"`；纯文本自动包裹 `<Chip.Label>`；带图标时显式组合：
    ```tsx
    <Chip color="success" variant="soft" size="sm">
      <CheckCircle2 className="size-3.5" />
      <Chip.Label>在线</Chip.Label>
    </Chip>
    ```
- **`Badge`（依附于元素的角标/红点）**：必须配合 `<Badge.Anchor>` 使用；无 `children` 时渲染为状态圆点：
  ```tsx
  <Badge.Anchor>
    <Button isIconOnly variant="ghost" aria-label="待确认收件箱">
      <Inbox className="size-4" />
    </Button>
    {pendingCount > 0 && (
      <Badge color="danger" variant="primary" size="sm" placement="top-right">
        {pendingCount}
      </Badge>
    )}
  </Badge.Anchor>
  ```

#### `Avatar` / `Kbd` / `EmptyState`
- `Avatar`：`size="sm" | "md" | "lg"`、`color="default" | "accent" | "success" | "warning" | "danger"`、`variant="default" | "soft"`。子组件：`Avatar.Image`、`Avatar.Fallback`。
- `Kbd`：`variant?: "default" | "light"`；组合 `<Kbd.Abbr keyValue="command" />`（支持 `command`/`ctrl`/`shift`/`option`/`alt`/`enter`/`escape` 等）+ `<Kbd.Content>K</Kbd.Content>`。
- `EmptyState`：直接从 `@heroui/react` 导入，用于空列表/空表格占位容器。

---

### 4.2 按钮与导航

#### `Button` / `ButtonGroup` / `ToggleButtonGroup`
- `Button`：
  - `variant?: "primary" | "secondary" | "tertiary" | "outline" | "ghost" | "danger" | "danger-soft"`（**无 `color` prop**）
  - `size?: "sm" | "md" | "lg"`、`fullWidth`、`isDisabled`、`isIconOnly`、`isPending`（**非 `isLoading`**）
  - 事件：`onPress={(e) => ...}`（推荐替代 `onClick`）
  - 加载态组合（需自行渲染 `Spinner color="current"`）：
    ```tsx
    <Button isPending={mutation.isPending} onPress={handleSave}>
      {({ isPending }) => (
        <>
          {isPending && <Spinner color="current" size="sm" />}
          保存更改
        </>
      )}
    </Button>
    ```
- `ToggleButtonGroup`（非常适合资产三视图切换：表格 / 卡片 / 日历）：
  ```tsx
  <ToggleButtonGroup
    selectionMode="single"
    disallowEmptySelection
    size="sm"
    selectedKeys={new Set([viewMode])}
    onSelectionChange={(keys) => {
      const next = Array.from(keys)[0];
      if (next) setViewMode(String(next) as ViewMode);
    }}
  >
    <ToggleButton id="table">表格</ToggleButton>
    <ToggleButton id="cards"><ToggleButtonGroup.Separator />卡片</ToggleButton>
    <ToggleButton id="calendar"><ToggleButtonGroup.Separator />日历</ToggleButton>
  </ToggleButtonGroup>
  ```

#### `Tabs`
- `variant?: "primary" | "secondary"`（`primary` 为胶囊滑块，`secondary` 为下划线风格，适合设置页）；`orientation?: "horizontal" | "vertical"`、`align?: "start" | "center" | "end"`。
- 受控：`selectedKey` + `onSelectionChange={(key: Key) => ...}`。
- **关键点**：`Tabs.Tab` 与 `Tabs.Panel` 用 `id` 对应（**非 `key`**），且**每个 `<Tabs.Tab>` 内必须放 `<Tabs.Indicator />`** 才会渲染滑动指示条：
  ```tsx
  <Tabs variant="secondary" selectedKey={tab} onSelectionChange={(k) => setTab(String(k))}>
    <Tabs.ListContainer>
      <Tabs.List aria-label="设置分类">
        <Tabs.Tab id="notifications">通知渠道<Tabs.Indicator /></Tabs.Tab>
        <Tabs.Tab id="ai">AI BYOK<Tabs.Indicator /></Tabs.Tab>
      </Tabs.List>
    </Tabs.ListContainer>
    <Tabs.Panel id="notifications" className="pt-4">...</Tabs.Panel>
    <Tabs.Panel id="ai" className="pt-4">...</Tabs.Panel>
  </Tabs>
  ```

---

### 4.3 覆盖层、菜单与全局通知

#### `Drawer`（资产编辑抽屉、移动端侧栏）
- 支持直接受控渲染 `<Drawer.Backdrop isOpen={isOpen} onOpenChange={setIsOpen} variant="blur">`（无需外层 `<Drawer>` trigger），或配合 `useOverlayState()` Hook（返回 `isOpen / open / close / toggle / setOpen`）。
- **`placement` 写在 `<Drawer.Content placement="right">`**（默认 `"bottom"`！）。
- 对话框内部任意 `<Button slot="close">` 自动关闭抽屉。
  ```tsx
  <Drawer.Backdrop isOpen={isOpen} onOpenChange={setIsOpen} variant="blur">
    <Drawer.Content placement="right" className="w-full max-w-xl">
      <Drawer.Dialog>
        <Drawer.CloseTrigger />
        <Drawer.Header>
          <Drawer.Heading>编辑资产</Drawer.Heading>
        </Drawer.Header>
        <Drawer.Body>{/* 滚动区域由 Drawer.Body 自动管理 */}</Drawer.Body>
        <Drawer.Footer>
          <Button slot="close" variant="secondary">取消</Button>
          <Button type="submit" form="asset-form">保存</Button>
        </Drawer.Footer>
      </Drawer.Dialog>
    </Drawer.Content>
  </Drawer.Backdrop>
  ```

#### `Modal`（全局 `⌘K` 智能舱、VPS 出机名片预览、导入导出弹窗）
- 与 `Drawer` 的关键差异：中间层是 **`Modal.Container`**（而非 `Drawer.Content`），支持 `placement="auto|center|top|bottom"`、`scroll="inside|outside"`、`size="xs|sm|md|lg|cover|full"`。
  ```tsx
  <Modal.Backdrop isOpen={cmdkOpen} onOpenChange={setCmdkOpen} variant="blur">
    <Modal.Container placement="top" size="lg" scroll="inside">
      <Modal.Dialog aria-label="Renewa 智能副驾" className="mt-[8vh] overflow-hidden p-0">
        {/* ⌘K 搜索与多模态对话内容 */}
      </Modal.Dialog>
    </Modal.Container>
  </Modal.Backdrop>
  ```

#### `AlertDialog`（危险操作二次确认：删除资产、重置 Demo、归档出机）
- 默认 `isDismissable={false}` 且 `isKeyboardDismissDisabled={true}`，强制用户显式点击按钮。
- 结构同 `Modal`：`AlertDialog.Backdrop` → `AlertDialog.Container` → `AlertDialog.Dialog` → `AlertDialog.Header`（可含 `<AlertDialog.Icon status="danger" />` + `AlertDialog.Heading`）→ `AlertDialog.Body` → `AlertDialog.Footer`。

#### `Dropdown` / `Popover` / `Tooltip`
- **`Dropdown`**：`<Button>` 可直接作为 `<Dropdown>` 第一个子元素（非按钮触发器用 `<Dropdown.Trigger>`）；动作监听写在 `<Dropdown.Menu onAction={(key: Key) => ...}>`；菜单项 `<Dropdown.Item id="..." textValue="..." variant="default|danger">` 内放 `<Label>` + 可选图标 + `<Kbd slot="keyboard" variant="light">`：
  ```tsx
  <Dropdown>
    <Button isIconOnly size="sm" variant="ghost" aria-label="更多操作"><MoreHorizontal className="size-4" /></Button>
    <Dropdown.Popover placement="bottom end">
      <Dropdown.Menu onAction={handleRowAction}>
        <Dropdown.Item id="renew" textValue="快速续期"><Label>快速续期</Label></Dropdown.Item>
        <Dropdown.Item id="card" textValue="生成出机名片"><Label>生成出机名片</Label></Dropdown.Item>
        <Separator />
        <Dropdown.Item id="delete" textValue="删除" variant="danger"><Label>删除资产</Label></Dropdown.Item>
      </Dropdown.Menu>
    </Dropdown.Popover>
  </Dropdown>
  ```
- **`Popover`**：`<Popover>` → 触发 `<Button>`（或 `<Popover.Trigger>`）+ `<Popover.Content placement="bottom end"><Popover.Arrow /><Popover.Dialog><Popover.Heading>...</Popover.Heading>...</Popover.Dialog></Popover.Content>`。
- **`Tooltip`**：非焦点元素必须包 `<Tooltip.Trigger>`；箭头使用 `<Tooltip.Content showArrow><Tooltip.Arrow />...</Tooltip.Content>`。

#### `Toast`（全局轻提示）
- 根部挂载 `<Toast.Provider placement="bottom end" />`。
- 命令式调用 `import { toast } from "@heroui/react"`：
  - `toast("消息")`、`toast.success("已保存")`、`toast.info("提示")`、`toast.warning("注意")`、**`toast.danger("失败")`**（**注意不是 `toast.error`！**）
  - 异步操作直接用 `toast.promise(promise, { loading: "...", success: (d) => "...", error: (e) => "..." })`；
  - 持久化更新：`const id = toast("检测中...", { isLoading: true, timeout: 0 }); toast.update(id, "拨测成功", { variant: "success", timeout: 4000 });`。

---

### 4.4 表单、输入与选择器

#### `TextField` / `Input` / `TextArea` / `InputGroup` / `SearchField`
- `TextField` 负责标签/校验/受控值：`value: string`、`onChange: (value: string) => void`（直接返回字符串，**非事件对象**）；内部 `<Input />` / `<TextArea />` 自动继承值，无需重复绑定 `value`/`onChange`。
- 带前后缀（币种符号、一键复制、密码显隐、快捷键提示）用 `InputGroup` 包裹在 `TextField` 内：
  ```tsx
  <TextField fullWidth value={apiKey} onChange={setApiKey}>
    <Label>API Key</Label>
    <InputGroup fullWidth variant="secondary">
      <InputGroup.Input type={show ? "text" : "password"} placeholder="sk-..." />
      <InputGroup.Suffix>
        <Button isIconOnly size="sm" variant="ghost" onPress={() => setShow((v) => !v)} aria-label="切换可见性">
          {show ? <EyeOff className="size-4" /> : <Eye className="size-4" />}
        </Button>
      </InputGroup.Suffix>
    </InputGroup>
    <Description>仅加密保存于本地 SQLite</Description>
    <FieldError />
  </TextField>
  ```
- `SearchField`：`value` + `onChange: (v: string) => void` + `onSubmit` + `onClear`，结构 `<SearchField><SearchField.Group variant="secondary"><SearchField.SearchIcon /><SearchField.Input placeholder="..." /><SearchField.ClearButton /></SearchField.Group></SearchField>`。

#### `NumberField`
- 受控：`value: number`、`onChange: (v: number | undefined) => void`（清空输入框可能传入 `NaN` 或 `undefined`，务必用 `Number.isFinite(v)` 防护）。
- 结构：`<NumberField minValue={0} step={0.01} variant="secondary"><Label>金额</Label><NumberField.Group><NumberField.DecrementButton /><NumberField.Input /><NumberField.IncrementButton /></NumberField.Group></NumberField>`。
- 金额换算原则：输入框允许用户输入主币种小数，提交前使用 `packages/shared` 的币种精度纯函数转成最小货币单位整数（`amount_minor`），严禁浮点数累加。

#### `Select` 与 `ComboBox`
- **`Select`（单选 / 多选）**：
  - 受控 API 为 **`value` + `onChange`**（**非 v2 的 `selectedKeys` / `onSelectionChange`**）；单选 `value: Key | null`，多选加 `selectionMode="multiple"`（同时在 `<ListBox selectionMode="multiple">` 传入），`value: Key[]`。
  - 选项使用 `<ListBox>` + `<ListBox.Item id="..." textValue="...">` + `<ListBox.ItemIndicator />`（**无 `<SelectItem>`**）。
  - 清除按钮必须用 `<Select.ClearButton />` 放在 `Select.Trigger` 内（渲染为 `<span>`，避免 `<button>` 嵌套非法 HTML）。
  ```tsx
  <Select fullWidth variant="secondary" placeholder="选择币种" value={currency} onChange={(v) => setCurrency(String(v ?? "CNY"))}>
    <Label>计费币种</Label>
    <Select.Trigger>
      <Select.Value />
      <Select.Indicator />
    </Select.Trigger>
    <Select.Popover>
      <ListBox>
        {CURRENCIES.map((c) => (
          <ListBox.Item key={c.code} id={c.code} textValue={`${c.code} ${c.name}`}>
            {c.code} · {c.name}
            <ListBox.ItemIndicator />
          </ListBox.Item>
        ))}
      </ListBox>
    </Select.Popover>
  </Select>
  ```
- **`ComboBox`（可搜索下拉，适合商家名、时区、区域机房选择）**：
  - 支持 `selectedKey` + `onSelectionChange`（或 `value` + `onChange`）以及 `allowsCustomValue` + `inputValue` + `onInputChange`。
  - 结构：`<ComboBox><Label /><ComboBox.InputGroup><Input placeholder="..." /><ComboBox.Trigger /></ComboBox.InputGroup><ComboBox.Popover><ListBox>...</ListBox></ComboBox.Popover></ComboBox>`。

#### `Switch` 与 `Checkbox`（⚠️ v3.2.0 重大破坏性结构变更）
HeroUI `v3.2.0` 起迁移至 React Aria 1.18 `*Field` + `*Button` 组合模型：
1. **`*.Control` 必须嵌套在 `*.Content` 内部**（不再是兄弟节点）；
2. **`*.Content` 本身渲染为 `<label>`**，其内直接写**纯文本**，**禁止嵌套 `<Label>`**；
3. `<Description>` / `<FieldError>` 放在 `*.Content` **外部**作为 `<Switch>` / `<Checkbox>` 的直接子节点；
4. 无文本标签的开关/复选框（如顶部隐私开关、表格勾选列）仍须保留 `*.Content` 包裹 `*.Control`，并在根节点提供 `aria-label`。
5. 受控属性均为 `isSelected` + `onChange={(checked: boolean) => void}`（**非 `onValueChange`**）。

```tsx
<Switch isSelected={privacyMode} onChange={setPrivacyMode} size="sm">
  <Switch.Content>
    <Switch.Control>
      <Switch.Thumb />
    </Switch.Control>
    隐私打码
  </Switch.Content>
  <Description>隐藏所有 IP 地址与金额，便于截图分享</Description>
</Switch>

<Checkbox isSelected={autoRenew} onChange={setAutoRenew} variant="secondary">
  <Checkbox.Content>
    <Checkbox.Control>
      <Checkbox.Indicator />
    </Checkbox.Control>
    开启自动续费
  </Checkbox.Content>
</Checkbox>
```

#### `TagGroup`（VPS 线路标签如 `CN2 GIA` / `CMIN2` 与资产筛选标签）
- `<TagGroup selectionMode="multiple" selectedKeys={...} onSelectionChange={...} onRemove={...} size="sm">` → `<Label />` + `<TagGroup.List items={tags}>{(tag) => <Tag id={tag.id} textValue={tag.label}>{tag.label}</Tag>}</TagGroup.List>`。提供 `onRemove` 时会自动渲染删除按钮。

---

### 4.5 日期与日历（配合 `@internationalized/date`）
- 统一使用 `parseDate("2026-12-31")`、`today(getLocalTimeZone())`、`CalendarDate`（ISO 日期 `YYYY-MM-DD` 与后端交互）。
- **`DatePicker`（资产表单的起止日、下次续费日、`cancel_by_at`）**：必须显式组合 `DateField.Group` + `DatePicker.Popover` + `Calendar`（可封装复用为 `<RenewaDatePicker />`）：
  ```tsx
  <DatePicker value={dateVal} onChange={setDateVal}>
    <Label>下次续费日</Label>
    <DateField.Group fullWidth variant="secondary">
      <DateField.Input>{(segment) => <DateField.Segment segment={segment} />}</DateField.Input>
      <DateField.Suffix>
        <DatePicker.Trigger><DatePicker.TriggerIndicator /></DatePicker.Trigger>
      </DateField.Suffix>
    </DateField.Group>
    <DatePicker.Popover>
      <Calendar aria-label="选择续费日期">
        <Calendar.Header>
          <Calendar.YearPickerTrigger>
            <Calendar.YearPickerTriggerHeading />
            <Calendar.YearPickerTriggerIndicator />
          </Calendar.YearPickerTrigger>
          <Calendar.NavButton slot="previous" />
          <Calendar.NavButton slot="next" />
        </Calendar.Header>
        <Calendar.Grid>
          <Calendar.GridHeader>{(day) => <Calendar.HeaderCell>{day}</Calendar.HeaderCell>}</Calendar.GridHeader>
          <Calendar.GridBody>{(date) => <Calendar.Cell date={date} />}</Calendar.GridBody>
        </Calendar.Grid>
        <Calendar.YearPickerGrid>
          <Calendar.YearPickerGridBody>{({ year }) => <Calendar.YearPickerCell year={year} />}</Calendar.YearPickerGridBody>
        </Calendar.YearPickerGrid>
      </Calendar>
    </DatePicker.Popover>
  </DatePicker>
  ```
- **`Calendar` 指示点**：`Calendar.Cell` 支持 render prop 嵌入 `<Calendar.CellIndicator />`，可用于紧凑日期面板打点；全屏月度续费日历主视图（需在每日格内显示多条品牌扣费胶囊与当日预计总额）则可构建基于 `@internationalized/date` 的响应式 7 列月历网格，并复用 HeroUI 语义变量与 `Popover` / `Drawer` 联动。

---

### 4.6 反馈与加载状态
- **`Alert`**：属性是 `status="default" | "accent" | "success" | "warning" | "danger"`（**非 `color`**）；子组件为 `Alert.Indicator`（**非 `Alert.Icon`**）、`Alert.Content`、`Alert.Title`、`Alert.Description`；可附加 `<Button>` 或 `<CloseButton />`。
- **`ProgressBar`**：到期剩余周期进度条、月度预算占比条；必须包含 `ProgressBar.Track` + `ProgressBar.Fill`：
  ```tsx
  <ProgressBar value={percent} color="accent" size="sm" aria-label="周期进度">
    <ProgressBar.Track>
      <ProgressBar.Fill />
    </ProgressBar.Track>
  </ProgressBar>
  ```
- **`Skeleton`**：独立骨架占位块（**无 v2 的 `isLoaded` 包裹模式**），条件渲染 `isLoading ? <Skeleton className="h-24 rounded-2xl" /> : <Content />`；`animationType?: "shimmer" | "pulse" | "none"`。
- **`Spinner`**：`size="sm" | "md" | "lg" | "xl"`、`color="current" | "accent" | "success" | "warning" | "danger"`（按钮内必传 `color="current"`）。

---

## 5. `Table` 与 `@tanstack/react-table` 集成规范

### 5.1 HeroUI v3 `Table` 复合结构
`Table` 是完整的复合组件，外层容器类名为 `.table-root`（避免冲突 Tailwind `.table`）：
```tsx
<Table variant="primary"> {/* 或 variant="secondary" 无灰底 */}
  <Table.ScrollContainer>
    <Table.Content
      aria-label="资产账本"
      sortDescriptor={sortDescriptor}
      onSortChange={(d) => setSorting(toSortingState(d))}
    >
      <Table.Header>...</Table.Header>
      <Table.Body renderEmptyState={() => <EmptyState>...</EmptyState>}>...</Table.Body>
    </Table.Content>
  </Table.ScrollContainer>
  <Table.Footer>
    <Pagination size="sm">...</Pagination>
  </Table.Footer>
</Table>
```

### 5.2 排序状态双向桥接（React Aria `SortDescriptor` ↔ TanStack `SortingState`）
```tsx
import type { SortDescriptor } from "@heroui/react";
import type { SortingState } from "@tanstack/react-table";

export function toSortDescriptor(sorting: SortingState): SortDescriptor | undefined {
  const first = sorting[0];
  if (!first) return undefined;
  return { column: first.id, direction: first.desc ? "descending" : "ascending" };
}

export function toSortingState(descriptor: SortDescriptor): SortingState {
  return [{ id: String(descriptor.column), desc: descriptor.direction === "descending" }];
}
```

表头与表体渲染模式（使用 `Table.SortableColumnHeader`）：
```tsx
<Table.Header>
  {table.getHeaderGroups()[0]?.headers.map((header) => (
    <Table.Column
      key={header.id}
      id={header.id}
      allowsSorting={header.column.getCanSort()}
      isRowHeader={header.id === "name"}
    >
      {({ sortDirection }) =>
        header.column.getCanSort() ? (
          <Table.SortableColumnHeader sortDirection={sortDirection}>
            {flexRender(header.column.columnDef.header, header.getContext())}
          </Table.SortableColumnHeader>
        ) : (
          flexRender(header.column.columnDef.header, header.getContext())
        )
      }
    </Table.Column>
  ))}
</Table.Header>
<Table.Body renderEmptyState={() => <EmptyState>暂无匹配资产</EmptyState>}>
  {table.getRowModel().rows.map((row) => (
    <Table.Row key={row.id} id={row.id}>
      {row.getVisibleCells().map((cell) => (
        <Table.Cell key={cell.id}>
          {flexRender(cell.column.columnDef.cell, cell.getContext())}
        </Table.Cell>
      ))}
    </Table.Row>
  ))}
</Table.Body>
```

> **⚠️ TanStack Table v8 vs v9 版本差异提醒**：HeroUI 官方文档中的 `tanstack-table.tsx` demo 使用了 v9 预览 API（`tableFeatures` + `useTable`）。若 `apps/web/package.json` 安装的是稳定版 `@tanstack/react-table@^8.x`，请使用标准 v8 API：`useReactTable`、`getCoreRowModel()`、`getSortedRowModel()`、`getFilteredRowModel()`、`getPaginationRowModel()`、`flexRender`；上述 HeroUI `<Table.*>` 渲染与排序桥接代码与 v8/v9 完全通用。

### 5.3 多选批量操作与分页
- **勾选列**：在 `Table.Content` 上设置 `selectionMode="multiple" selectedKeys={selectedKeys} onSelectionChange={setSelectedKeys}`，列内渲染 `<Checkbox aria-label="..." slot="selection" variant="secondary"><Checkbox.Content><Checkbox.Control><Checkbox.Indicator /></Checkbox.Control></Checkbox.Content></Checkbox>`。
- **分页底栏**：在 `<Table.Footer>` 中组合 `<Pagination size="sm"><Pagination.Summary /><Pagination.Content><Pagination.Item><Pagination.Previous onPress={...}><Pagination.PreviousIcon />上一页</Pagination.Previous></Pagination.Item>...</Pagination.Content></Pagination>`。

---

## 6. 高频踩坑速查表（v2 / 直觉 vs v3.2 正确写法）

| 踩坑点 | ❌ 错误写法（v2 或旧版 v3） | ✅ HeroUI v3.2 正确写法 |
| :--- | :--- | :--- |
| 样式顺序 | `@heroui/styles` 在前或漏引 | `@import "tailwindcss";` 在前，紧接 `@import "@heroui/styles";` |
| 根 Provider | 包裹 `<HeroUIProvider>` | 无需 Provider；只需在根部放 `<Toast.Provider />` |
| Button 样式与加载 | `<Button color="primary" isLoading>` | `<Button variant="primary" isPending>{({isPending}) => ...<Spinner color="current" size="sm" />}</Button>` |
| Button 点击 | `onClick` | 优先 `onPress`（React Aria 统一触摸/键盘/鼠标语义） |
| Card 内容区 | `<CardBody>` | `<Card.Content>`（完整为 `Card.Header / Title / Description / Content / Footer`） |
| 卡片内输入框 | `<Input isInSurface />` | `<Input variant="secondary" />`（`isInSurface` 已移除） |
| Chip 颜色 | `<Chip color="primary">` | `<Chip color="accent" variant="soft">`（color 仅 `default/accent/success/warning/danger`） |
| Badge 用途 | 单独拿 `<Badge>` 当状态标签 | 独立标签用 `<Chip>`；`<Badge>` 仅配 `<Badge.Anchor>` 做角标/状态点 |
| Select 受控与选项 | `selectedKeys` + `<SelectItem>` | `value` + `onChange` + `<Select.Popover><ListBox><ListBox.Item id textValue>` |
| Switch / Checkbox | `Control` 与 `Content` 并列且内嵌 `<Label>` | `*.Control` 嵌套在 `*.Content` 内，纯文本作标签，`Description` 放外部作兄弟 |
| Switch 回调 | `onValueChange` | `isSelected` + `onChange={(v: boolean) => ...}` |
| Tabs 标识与指示条 | `<Tab key="a" title="A">` | `<Tabs.Tab id="a">A<Tabs.Indicator /></Tabs.Tab>` + `<Tabs.Panel id="a">` |
| Drawer vs Modal | 两者都用 `Content` 或都用 `Container` | Drawer 用 `Drawer.Content placement="right"`；Modal/AlertDialog 用 `Modal.Container size="lg"` |
| Toast 错误提示 | `toast.error("...")` | `toast.danger("...")` |
| Alert 语法 | `<Alert color="danger"><Alert.Icon />` | `<Alert status="danger"><Alert.Indicator /><Alert.Content>...</Alert.Content></Alert>` |
| ProgressBar | `<Progress value={50} />` | `<ProgressBar value={50}><ProgressBar.Track><ProgressBar.Fill /></ProgressBar.Track></ProgressBar>` |
| Skeleton | `<Skeleton isLoaded={!loading}>...</Skeleton>` | 条件渲染：`loading ? <Skeleton className="..." /> : <Content />` |
| Tooltip 延迟 | 不配延迟导致悬停 1.5s 才弹出 | CSS `:root { --tooltip-delay: 250ms; --tooltip-close-delay: 120ms; }` |
| TypeScript Props | `Button.RootProps` | `import type { ButtonRootProps } from "@heroui/react"` 或 `Button["RootProps"]` |
| Text 组件 | `import { Text } from "@heroui/react"` | 已重命名为 `Typography` |
| `tailwind-variants` v4 | 给 `tv()` 传非空 `twMergeConfig` | HeroUI 重导出 `tv` 关闭了 `twMerge`，需配置请从 `tailwind-variants/config` 导入 |

---

## 7. Renewa 前端路由结构与组件拆分蓝图

### 7.1 技术栈职责分工
- **路由**：`@tanstack/react-router`（代码式路由树，支持鉴权 `beforeLoad` 守卫与类型安全 Search Params，如 `/assets?view=table&kind=vps&q=...`）
- **服务端状态**：`@tanstack/react-query`（统一 Query Key 工厂、乐观更新、Mutation 后按域精确失效）
- **客户端 UI 状态**：轻量 React Context（`ThemeContext`、`PrivacyModeContext`、`CmdKContext`、`AuthContext`），零冗余全局状态库
- **表格与日期**：`@tanstack/react-table` + HeroUI `Table`、`@internationalized/date`
- **图标与可视化**：`lucide-react` + 自绘轻量语义化 SVG 图表（支出环图、30 天扣费曲线/时间轴、Pulse 30 格心跳脉冲条、剩余价值折损条），零重型图表包膨胀

### 7.2 页面路由树设计

```text
/                                  -> 重定向或渲染 _app 仪表盘（按鉴权状态跳转 /setup 或 /login）
├── /setup                         -> 首次冷启动管理员初始化页（若已初始化则重定向 /login）
├── /login                         -> 登录页（DEMO_MODE 下展示一键体验演示账号横幅与倒计时）
├── /register                      -> 注册页（受 system_settings.allow_registration 开关控制）
│
├── /s/$slug                       -> 【公开免鉴权】脱敏资产状态墙（可选隐藏金额/IP + 在线率脉冲条）
├── /card/$slug                    -> 【公开免鉴权】单台 VPS 出机剩余价值名片页（支持一键复制文案/截图导出）
│
└── _app（受鉴权保护主壳：左侧可折叠导航栏 + 顶栏 ⌘K 入口/隐私开关/收件箱角标/主题切换 + 全局拖拽区）
    ├── /                          -> Bento Grid 总览仪表盘
    ├── /assets                    -> 多态资产账本（Search Params 控制 view=table|cards|calendar & 筛选条件）
    ├── /assets/$assetId           -> 单资产详情页（VPS 硬件/流量/实时剩余价值计算器/合租席位/域名 RDAP&SSL/关联拨测/历史日志）
    ├── /calendar                  -> 独立全屏续费日历视图（月度扣费打点 + 当日预计总额 + iCal 订阅入口）
    ├── /pulse                     -> Pulse 轻量在线拨测面板（HTTP/TCP 心跳脉冲条、延迟趋势、快速新建与立即拨测）
    ├── /inbox                     -> Agent 待确认收件箱（Web/TG/Email/Watchdog 提案筛选 + Diff 卡片一键批准/驳回/编辑后入库）
    └── /settings                  -> 系统与集成设置页（Tabs 分栏）
        ├── ?tab=profile           -> 个人资料、主币种、时区、修改密码
        ├── ?tab=currencies        -> 汇率管理（自动汇率同步时间 + 用户自定义覆盖汇率）
        ├── ?tab=notifications     -> 7 类通知渠道（TG/Bark/SMTP/企微/飞书/ntfy/Webhook）+ 测试发送 + 提醒规则 + 发送日志
        ├── ?tab=ai                -> AI BYOK 模型配置（OpenAI/Anthropic/Gemini/OpenAI-Compatible + 连通性测试 + 主动巡检开关）
        ├── ?tab=integrations      -> Telegram Bot 双向绑定 + IMAP 邮箱抓取源 + 入站邮件 Webhook + 公开分享/iCal 管理
        ├── ?tab=import-export     -> JSON 导入导出（兼容 Wallos / Renewlet 导入预览）
        └── ?tab=admin             -> 【仅 admin 角色】开放注册开关、演示模式状态、系统健康信息
```

### 7.3 `apps/web/src/` 目录与组件拆分蓝图

```text
apps/web/src/
├── main.tsx                       # 挂载 QueryClientProvider + RouterProvider + Toast.Provider
├── router.tsx                     # TanStack Router 路由树与 /setup、/login 守卫
├── styles/
│   └── index.css                  # @import "tailwindcss"; @import "@heroui/styles"; + 全局变量调优
├── lib/
│   ├── api-client.ts              # 统一 fetch 封装（credentials: "include"、标准错误解码、SSE 流解析）
│   ├── query-keys.ts              # 全域 TanStack Query Key 工厂（assets/monitors/proposals/settings/rates）
│   ├── format.ts                  # 基于 packages/shared 金额/日期/剩余价值格式化 + 隐私打码辅助
│   └── brand.ts                   # 品牌主题色微光梯度与首字母回退生成
├── contexts/
│   ├── auth-context.tsx           # 当前用户、实例状态（needsSetup / allowRegistration / demoMode）
│   ├── theme-context.tsx          # 封装唯一 useTheme("system") 实例
│   ├── privacy-context.tsx        # 全局隐私打码开关（持久化 localStorage，一键隐藏 IP 与金额）
│   └── cmdk-context.tsx           # 全局 ⌘K / Ctrl+K 快捷键监听、拖拽文件唤醒与副驾打开状态
├── components/
│   ├── layout/
│   │   ├── AppShell.tsx           # 桌面侧边栏 + 移动端 Drawer 导航 + 顶部栏 + 全局拖放浮层提示
│   │   ├── TopBar.tsx             # ⌘K 触发按钮（带 Kbd）、隐私打码 Switch、Agent 收件箱 Badge.Anchor、主题切换 Dropdown
│   │   └── DemoBanner.tsx         # DEMO_MODE 下的顶部 Alert（提示演示边界与重置倒计时）
│   ├── common/
│   │   ├── PrivacyText.tsx        # 受 PrivacyContext 控制的金额/IP 模糊打码组件（悬停或点按可临时查看/复制）
│   │   ├── RenewaDatePicker.tsx   # 封装 HeroUI v3 DatePicker + Calendar + ISO YYYY-MM-DD 双向转换
│   │   ├── ConfirmDialog.tsx      # 封装 HeroUI AlertDialog 危险确认弹窗
│   │   └── CopyButton.tsx         # 带 Tooltip + Toast 反馈的一键复制按钮
│   ├── charts/                    # 纯 React + SVG 轻量可视化组件（自动响应 HeroUI CSS 变量）
│   │   ├── SpendDonutChart.tsx    # 资产类型/分类支出环形图
│   │   ├── RenewalTimelineChart.tsx # 未来 30 天每日预计扣费柱状/折线图
│   │   └── PulseBarSvg.tsx        # 30 格心跳在线脉冲条（每格 Hover 显示时间戳、状态与延迟 ms）
│   ├── dashboard/
│   │   ├── BentoDashboard.tsx     # 12 列响应式 Bento Grid 容器
│   │   ├── KpiSummaryCard.tsx     # 月均/年化主币种支出 + 同比/合租净支出 KPI 卡片
│   │   ├── UpcomingRenewalsCard.tsx # 近期 30 天扣费与试用 cancel_by_at 防反薅预警卡片
│   │   ├── PulseOverviewCard.tsx  # VPS/站点在线率总览与异常节点快速跳转
│   │   └── PendingInboxCard.tsx   # Agent 待确认提案提醒与一键处理预览
│   ├── assets/
│   │   ├── AssetsToolbar.tsx      # SearchField + 类型/状态 Select + TagGroup 筛选 + 三视图 ToggleButtonGroup + 新增 Button
│   │   ├── AssetsTableView.tsx    # TanStack Table + HeroUI Table（排序、勾选、行内续期、隐私打码、Dropdown 行菜单）
│   │   ├── AssetsCardGridView.tsx # 品牌色微光卡片网格（到期 ProgressBar、剩余价值 Chip、VPS 硬件摘要、快捷操作）
│   │   ├── RenewalCalendarView.tsx# 续费月历视图（按日打点、当日合计、点选日期侧栏/Popover 明细）
│   │   ├── AssetEditorDrawer.tsx  # 右侧 Drawer 表单：基础计费字段 + 多态切换（VPS 硬件/流量/线路、Domain RDAP/SSL、合租席位）
│   │   ├── VpsResidualCalculator.tsx # 实时剩余价值面板（剩余天数、原币种/主币种残值、二手溢价输入试算）
│   │   └── VpsTradeCardModal.tsx  # 一键生成/复制/分享 VPS 出机名片 Modal（配置脱敏选项与公开链接）
│   ├── pulse/
│   │   ├── PulseMonitorList.tsx   # 在线拨测卡片/列表（PulseBarSvg、可用率 Chip、当前延迟、手动触发拨测）
│   │   └── MonitorEditorDrawer.tsx# HTTP/TCP 拨测任务创建/编辑抽屉（关联已有资产或独立目标）
│   ├── agent/
│   │   ├── CmdKPaletteModal.tsx   # 全局 ⌘K 智能舱：上半区毫秒级本地资产/路由跳转 + 下半区多模态 Agent 对话（支持粘贴/拖入截图）
│   │   ├── ProposalDiffCard.tsx   # 【核心 Generative UI】结构化变更前后 Diff 卡片（新增/续期/修改/归档），支持展开微调后确认入库或驳回
│   │   ├── AgentInboxList.tsx     # 待确认收件箱列表（按来源 Web/TG/Email/Watchdog 与状态筛选，批量/单条审核）
│   │   └── WatchdogBriefCard.tsx  # 吃灰 VPS / 防反薅巡检简报卡片（联动一键生成归档/关自动续费提案）
│   ├── settings/
│   │   ├── NotificationChannelsPanel.tsx # 7 类通知渠道 CRUD 抽屉 + 脱敏密钥占位 + 测试推送 + 规则与日志表
│   │   ├── AiByokSettingsPanel.tsx       # AI 提供商选择、Base URL、脱敏 API Key、视觉/对话模型配置 + 连通性测试
│   │   ├── MailTelegramPanel.tsx         # IMAP 轮询源、入站 Webhook 密钥生成与复制、Telegram Bot 绑定指引
│   │   ├── CurrencyRatesPanel.tsx        # 汇率表 + 手动同步 + 自定义覆盖汇率
│   │   ├── ShareAndIcalPanel.tsx         # 公开状态墙开关配置、iCal 订阅链接复制与令牌轮换
│   │   └── ImportExportPanel.tsx         # JSON 导出与 Wallos/Renewlet/Renewa 导入预览
│   └── public/
│       ├── PublicStatusPage.tsx   # `/s/$slug` 公开脱敏资产与在线率脉冲墙
│       └── PublicVpsCardPage.tsx  # `/card/$slug` 单台 VPS 出机剩余价值名片（高质感卡片布局，适合截图发论坛）
└── pages/                         # 对应路由文件的薄壳页面装配层
```

### 7.4 Wave 2 前端落地优先级建议
1. **阶段 A（骨架与鉴权通畅）**：`styles/index.css`、`api-client.ts`、`contexts/*`、`AppShell`、`TopBar`、`/setup`、`/login`、`/register`。
2. **阶段 B（核心账本与视觉标杆）**：`BentoDashboard`、`/assets` 三视图（`AssetsTableView` / `AssetsCardGridView` / `RenewalCalendarView`）、`AssetEditorDrawer`（完整多态表单 + 合租席位）、`PrivacyText`、`/assets/$assetId`（含 `VpsResidualCalculator` 与 RDAP/SSL 手动刷新）。
3. **阶段 C（确定性自动化界面）**：`/pulse` 脉冲监控面板（`PulseBarSvg` + `MonitorEditorDrawer`）、`/settings` 全套设置分栏（通知 7 渠道、汇率、公开分享/iCal、Wallos/Renewlet 导入导出）、`/s/$slug` 与 `/card/$slug` 公开页。
4. **阶段 D（智能 Agent 交互面）**：全局 `CmdKPaletteModal`（本地跳转 + 多模态拖拽/粘贴 + SSE 流式对话）、`ProposalDiffCard`、`AgentInboxList`、`WatchdogBriefCard`、AI BYOK 与 Telegram/IMAP 接入设置。
