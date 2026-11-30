"use client"

import {
  SharedMessageEditor,
  type UploadedMessageEditorImage,
} from "@/components/chat/shared-message-editor"

type CustomerMessageEditorProps = {
  textOnly?: boolean
  disabled?: boolean
  uploadingAsset?: boolean
  onSend: (html: string) => Promise<void>
  onUploadImage: (file: File) => Promise<UploadedMessageEditorImage | null>
  onSendAttachment: (file: File) => Promise<void>
}

export function CustomerMessageEditor({
  disabled = false,
  uploadingAsset = false,
  onSend,
  onUploadImage,
  textOnly,
  onSendAttachment,
}: CustomerMessageEditorProps) {
  return (
    <SharedMessageEditor
      variant="customer"
      disabled={disabled}
      uploadingAsset={uploadingAsset}
      manageLocalUploading
      onSend={onSend}
      textOnly={textOnly}
      onUploadImage={onUploadImage}
      onSendAttachment={onSendAttachment}
    />
  )
}
