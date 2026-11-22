import { toast } from "sonner";
import { authenticatedFetch } from "@/lib/auth-fetch";
import { buildBackendUrl } from "@/lib/env-config";
import { responseFilename } from "@/lib/response-filename";

// Authenticated bytes must be handed to the browser rather than linked directly.
export async function downloadArtifactFile(path: string, filename: string): Promise<void> {
	try {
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
	} catch {
		toast.error("Could not download this artifact");
	}
}
