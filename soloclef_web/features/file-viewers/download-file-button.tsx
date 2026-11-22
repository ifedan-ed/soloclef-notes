"use client";

import { Download } from "lucide-react";
import { useState } from "react";
import { toast } from "sonner";
import { Button } from "@/components/ui/button";
import { authenticatedFetch } from "@/lib/auth-fetch";
import { buildBackendUrl } from "@/lib/env-config";
import { responseFilename } from "@/lib/response-filename";

export async function downloadFile(path: string, filename: string): Promise<void> {
	const response = await authenticatedFetch(buildBackendUrl(path));
	if (!response.ok) throw new Error("Download failed");
	const url = URL.createObjectURL(await response.blob());
	const anchor = document.createElement("a");
	anchor.href = url;
	anchor.download = responseFilename(response.headers.get("content-disposition")) ?? filename;
	document.body.appendChild(anchor);
	anchor.click();
	anchor.remove();
	URL.revokeObjectURL(url);
}

export function DownloadFileButton({
	path,
	filename,
	className,
	appearance = "icon",
}: {
	path: string;
	filename: string;
	className?: string;
	appearance?: "icon" | "text";
}) {
	const [downloading, setDownloading] = useState(false);

	const handleClick = async () => {
		setDownloading(true);
		try {
			await downloadFile(path, filename);
		} catch {
			toast.error("Could not download this file");
		} finally {
			setDownloading(false);
		}
	};

	return (
		<Button
			type="button"
			variant="ghost"
			size={appearance === "icon" ? "icon" : "sm"}
			className={className}
			disabled={downloading}
			onClick={handleClick}
		>
			{appearance === "text" ? (
				"Download"
			) : (
				<>
					<Download className="size-4" />
					<span className="sr-only">Download {filename}</span>
				</>
			)}
		</Button>
	);
}
