import { createRoot } from 'react-dom/client'
import { App } from './app/App.tsx'
import { BackendProvider } from './backend/BackendProvider.tsx'
import { installExternalLinkGuard } from './externalLinkGuard.ts'
import { ConfirmProvider } from './ui/Confirm.tsx'
import { ToastProvider } from './ui/Toast.tsx'
import './styles/tokens.css'
import './styles/base.css'
import './styles/components.css'
import './styles/select.css'
import './styles/pages.css'
import './styles/git.css'
import './styles/files.css'
import './styles/media.css'
import './styles/file-drilldown.css'
import './styles/appearance.css'

const host = document.getElementById('app')
if (host) {
  installExternalLinkGuard()
  createRoot(host).render(
    <ToastProvider>
      <ConfirmProvider>
        <BackendProvider>
          <App />
        </BackendProvider>
      </ConfirmProvider>
    </ToastProvider>,
  )
}
