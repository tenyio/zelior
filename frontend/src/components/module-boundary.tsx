import { Component, Suspense, type ReactNode } from "react"

import { Button } from "@/components/ui/button"

export class ModuleBoundary extends Component<{
  children: ReactNode
  failureActions?: ReactNode
}> {
  state = { failed: false }

  static getDerivedStateFromError() {
    return { failed: true }
  }

  render() {
    if (this.state.failed) {
      return (
        <div className="grid justify-items-start gap-3 p-4">
          <p role="alert">页面加载失败，请刷新后重试。</p>
          <div className="flex flex-wrap items-center gap-2">
            <Button onClick={() => window.location.reload()}>刷新页面</Button>
            {this.props.failureActions}
          </div>
        </div>
      )
    }
    return (
      <Suspense fallback={<p role="status" className="p-4">正在加载页面…</p>}>
        {this.props.children}
      </Suspense>
    )
  }
}
